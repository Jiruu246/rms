package integration_tests

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"

	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/mediaasset"
	"github.com/Jiruu246/rms/internal/ent/mediaupload"
	"github.com/Jiruu246/rms/internal/server"
	"github.com/Jiruu246/rms/pkg/pagination"
	"github.com/Jiruu246/rms/pkg/storage"
	"github.com/google/uuid"
)

const testMediaBaseURL = "https://media.example.com"

// menuItemImageAPI calls the API with one storage provider kept across
// requests, since an upload spans several of them.
type menuItemImageAPI struct {
	s       *MenuItemTestSuite
	storage *fakeStorageProvider
}

func (s *MenuItemTestSuite) newImageAPI() *menuItemImageAPI {
	return &menuItemImageAPI{s: s, storage: newFakeStorageProvider()}
}

func (a *menuItemImageAPI) request(userID uuid.UUID, method, url string, body any) *httptest.ResponseRecorder {
	payload, err := json.Marshal(body)
	a.s.Require().NoError(err)

	cfg := *a.s.cfg
	cfg.R2.PublicBaseURL = testMediaBaseURL
	req := httptest.NewRequest(method, url, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	server.New(&cfg, a.s.client, a.storage, middlewareForUser(userID)).Engine().ServeHTTP(w, req)
	return w
}

// upload requests an upload for the item and puts the object in storage, as a
// client would through the presigned URL.
func (a *menuItemImageAPI) upload(userID uuid.UUID, item *ent.MenuItem) uuid.UUID {
	w := a.request(userID, http.MethodPost, menuItemImageURL(item.ID)+"/uploads",
		dto.CreateUploadRequest{ContentType: "image/png", SizeBytes: 2048})
	a.s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	uploadID := decodeData[dto.CreateUploadResult](a.s, w).UploadID

	row, err := a.s.client.MediaUpload.Get(a.s.T().Context(), uploadID)
	a.s.Require().NoError(err)
	a.s.Equal(mediaupload.PurposeMenuItemImage, row.Purpose)
	a.storage.objects[storage.ObjectKey(row.ObjectKey)] = storage.ObjectMetadata{ContentType: "image/png", SizeBytes: 2048}
	return uploadID
}

func (a *menuItemImageAPI) attach(userID uuid.UUID, item *ent.MenuItem) dto.MenuItem {
	w := a.request(userID, http.MethodPut, menuItemImageURL(item.ID),
		dto.UpdateMenuItemImageRequest{UploadID: a.upload(userID, item)})
	a.s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	return decodeData[dto.MenuItem](a.s, w)
}

// currentAsset returns the asset attached to the item, or nil.
func (a *menuItemImageAPI) currentAsset(item *ent.MenuItem) *ent.MediaAsset {
	asset, err := item.QueryImageAsset().Only(a.s.T().Context())
	if ent.IsNotFound(err) {
		return nil
	}
	a.s.Require().NoError(err)
	return asset
}

func (a *menuItemImageAPI) requireRetired(asset *ent.MediaAsset) {
	stored, err := a.s.client.MediaAsset.Get(a.s.T().Context(), asset.ID)
	a.s.Require().NoError(err)
	a.s.Equal(mediaasset.StatusDeleted, stored.Status)
	a.s.NotContains(a.storage.objects, storage.ObjectKey(asset.StorageKey))
}

func menuItemImageURL(id uuid.UUID) string {
	return menuItemURL(id) + "/images/main"
}

func (s *MenuItemTestSuite) TestAttachMenuItemImage() {
	restaurant := s.setupRestaurant()
	owner := restaurant.OwnerID
	item := s.setupMenuItem(restaurant)
	api := s.newImageAPI()

	attached := api.attach(owner, item)
	first := api.currentAsset(item)
	s.Require().NotNil(first)
	firstURL := testMediaBaseURL + "/" + first.StorageKey
	s.Equal(firstURL, attached.ImageURL)

	s.Run("ShownOnEveryRead", func() {
		w := api.request(owner, http.MethodGet, menuItemURL(item.ID), nil)
		s.Equal(firstURL, decodeData[dto.MenuItem](s, w).ImageURL)

		w = api.request(owner, http.MethodGet, menuItemAPIBase+"?restaurant_id="+restaurant.ID.String(), nil)
		page := decodeData[pagination.PageResponse[dto.MenuItemListItem]](s, w)
		s.Require().Len(page.Data, 1)
		s.Equal(firstURL, page.Data[0].ImageURL)

		w = api.request(owner, http.MethodPatch, menuItemURL(item.ID), map[string]any{"name": "Renamed"})
		s.Equal(firstURL, decodeData[dto.MenuItem](s, w).ImageURL)
	})

	s.Run("ReplaceRetiresPrevious", func() {
		replaced := api.attach(owner, item)
		second := api.currentAsset(item)
		s.Require().NotNil(second)
		s.NotEqual(first.ID, second.ID)
		s.Equal(testMediaBaseURL+"/"+second.StorageKey, replaced.ImageURL)
		api.requireRetired(first)
	})
}

func (s *MenuItemTestSuite) TestClearMenuItemImage() {
	restaurant := s.setupRestaurant()
	item := s.setupMenuItem(restaurant)
	api := s.newImageAPI()
	api.attach(restaurant.OwnerID, item)
	asset := api.currentAsset(item)
	s.Require().NotNil(asset)

	// The second call clears an already-empty slot.
	for range 2 {
		w := api.request(restaurant.OwnerID, http.MethodDelete, menuItemImageURL(item.ID), nil)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		s.Empty(decodeData[dto.MenuItem](s, w).ImageURL)
	}
	s.Nil(api.currentAsset(item))
	api.requireRetired(asset)
}

func (s *MenuItemTestSuite) TestDeleteMenuItemWithImage() {
	restaurant := s.setupRestaurant()
	item := s.setupMenuItem(restaurant)
	api := s.newImageAPI()
	api.attach(restaurant.OwnerID, item)
	asset := api.currentAsset(item)
	s.Require().NotNil(asset)

	s.Run("StorageFailure_ChangesNothing", func() {
		api.storage.deleteErr = errors.New("storage unavailable")
		defer func() { api.storage.deleteErr = nil }()

		for _, url := range []string{menuItemURL(item.ID), menuItemImageURL(item.ID)} {
			w := api.request(restaurant.OwnerID, http.MethodDelete, url, nil)
			s.Equal(http.StatusInternalServerError, w.Code, url)
		}

		w := api.request(restaurant.OwnerID, http.MethodGet, menuItemURL(item.ID), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		s.Equal(testMediaBaseURL+"/"+asset.StorageKey, decodeData[dto.MenuItem](s, w).ImageURL)
		current := api.currentAsset(item)
		s.Require().NotNil(current)
		s.Equal(mediaasset.StatusActive, current.Status)
		s.Contains(api.storage.objects, storage.ObjectKey(asset.StorageKey))
	})

	s.Run("RetryDeletesItemAndImage", func() {
		w := api.request(restaurant.OwnerID, http.MethodDelete, menuItemURL(item.ID), nil)
		s.Require().Equal(http.StatusNoContent, w.Code, w.Body.String())

		stored, err := s.client.MenuItem.Get(s.T().Context(), item.ID)
		s.Require().NoError(err)
		s.NotNil(stored.DeletedAt)
		s.Nil(stored.ImageMediaAssetID)
		api.requireRetired(asset)
	})
}

func (s *MenuItemTestSuite) TestMenuItemImageRejected() {
	restaurant := s.setupRestaurant()
	owner := restaurant.OwnerID
	item := s.setupMenuItem(restaurant)
	api := s.newImageAPI()
	validUpload := dto.CreateUploadRequest{ContentType: "image/png", SizeBytes: 2048}

	// requireAllRejected calls each image endpoint and expects status.
	requireAllRejected := func(userID uuid.UUID, imageURL string, status int) {
		w := api.request(userID, http.MethodPost, imageURL+"/uploads", validUpload)
		s.Equal(status, w.Code, "request upload")
		w = api.request(userID, http.MethodPut, imageURL, dto.UpdateMenuItemImageRequest{UploadID: uuid.New()})
		s.Equal(status, w.Code, "attach")
		w = api.request(userID, http.MethodDelete, imageURL, nil)
		s.Equal(status, w.Code, "clear")
	}

	s.Run("OtherOwner_NotFound", func() {
		requireAllRejected(s.setupRestaurant().OwnerID, menuItemImageURL(item.ID), http.StatusNotFound)
	})

	s.Run("UnknownSlot_BadRequest", func() {
		requireAllRejected(owner, menuItemURL(item.ID)+"/images/logo", http.StatusBadRequest)
	})

	s.Run("InvalidID_BadRequest", func() {
		requireAllRejected(owner, menuItemAPIBase+"/invalid-id/images/main", http.StatusBadRequest)
	})

	s.Run("DisallowedFile_BadRequest", func() {
		for _, req := range []dto.CreateUploadRequest{
			{ContentType: "image/svg+xml", SizeBytes: 2048},
			{ContentType: "image/png", SizeBytes: 10<<20 + 1},
		} {
			w := api.request(owner, http.MethodPost, menuItemImageURL(item.ID)+"/uploads", req)
			s.Equal(http.StatusBadRequest, w.Code)
		}
	})

	s.Run("UploadForOtherPurpose_BadRequest", func() {
		w := api.request(owner, http.MethodPost, "/api/restaurants/"+restaurant.ID.String()+"/images/logo/uploads", validUpload)
		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		logoUpload := decodeData[dto.CreateUploadResult](s, w).UploadID

		w = api.request(owner, http.MethodPut, menuItemImageURL(item.ID), dto.UpdateMenuItemImageRequest{UploadID: logoUpload})
		s.Equal(http.StatusBadRequest, w.Code)
	})

	s.Run("DeletedItem_NotFound", func() {
		w := api.request(owner, http.MethodDelete, menuItemURL(item.ID), nil)
		s.Require().Equal(http.StatusNoContent, w.Code)
		requireAllRejected(owner, menuItemImageURL(item.ID), http.StatusNotFound)
	})
}
