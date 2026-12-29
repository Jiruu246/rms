package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/mediaasset"
	"github.com/Jiruu246/rms/internal/ent/mediaupload"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/Jiruu246/rms/pkg/storage"
)

// fakeStorageProvider is a real (non-mock) in-memory implementation of
// storage.StorageProvider, per the task's request for a fake rather than an
// assertion-driven mock — CreateUpload/ConsumeUpload exercise it exactly as
// a real provider would behave.
type fakeStorageProvider struct {
	grantErr  error
	deleteErr error
	objects   map[storage.ObjectKey]storage.ObjectMetadata
	statErr   map[storage.ObjectKey]error
	grantReqs []storage.UploadRequest
}

func newFakeStorageProvider() *fakeStorageProvider {
	return &fakeStorageProvider{
		objects: make(map[storage.ObjectKey]storage.ObjectMetadata),
		statErr: make(map[storage.ObjectKey]error),
	}
}

func (f *fakeStorageProvider) CreateUploadGrant(_ context.Context, req storage.UploadRequest) (*storage.UploadGrant, error) {
	f.grantReqs = append(f.grantReqs, req)
	if f.grantErr != nil {
		return nil, f.grantErr
	}
	return &storage.UploadGrant{
		Method:    "PUT",
		URL:       "https://example.com/" + string(req.Key),
		Headers:   map[string]string{"Content-Type": req.ContentType},
		ObjectKey: req.Key,
		ExpiresAt: time.Now().Add(req.Expiry),
	}, nil
}

func (f *fakeStorageProvider) StatObject(_ context.Context, key storage.ObjectKey) (*storage.StoredObject, error) {
	if err, ok := f.statErr[key]; ok {
		return nil, err
	}
	meta, ok := f.objects[key]
	if !ok {
		return nil, apperr.NotFound("object %q", key)
	}
	return &storage.StoredObject{Key: key, Metadata: meta}, nil
}

func (f *fakeStorageProvider) CopyObject(_ context.Context, src, dst storage.ObjectKey) error {
	meta, ok := f.objects[src]
	if !ok {
		return apperr.NotFound("object %q", src)
	}
	f.objects[dst] = meta
	return nil
}

func (f *fakeStorageProvider) DeleteObject(_ context.Context, key storage.ObjectKey) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	delete(f.objects, key)
	return nil
}

func (f *fakeStorageProvider) putObject(key storage.ObjectKey, meta storage.ObjectMetadata) {
	f.objects[key] = meta
}

type MockMediaUploadRepository struct {
	mock.Mock
}

func (m *MockMediaUploadRepository) Create(ctx context.Context, params repos.CreateMediaUploadParams) (*ent.MediaUpload, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*ent.MediaUpload), args.Error(1)
}

func (m *MockMediaUploadRepository) GetByID(ctx context.Context, ownerID, id uuid.UUID) (*ent.MediaUpload, error) {
	args := m.Called(ctx, ownerID, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*ent.MediaUpload), args.Error(1)
}

func (m *MockMediaUploadRepository) Consume(ctx context.Context, ownerID, id uuid.UUID, params repos.ConsumeMediaUploadParams) (*ent.MediaAsset, error) {
	args := m.Called(ctx, ownerID, id, params)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*ent.MediaAsset), args.Error(1)
}

type MockMediaAssetRepository struct {
	mock.Mock
}

func (m *MockMediaAssetRepository) GetByID(ctx context.Context, id uuid.UUID) (*ent.MediaAsset, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*ent.MediaAsset), args.Error(1)
}

func (m *MockMediaAssetRepository) Delete(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func TestMediaService_CreateUpload(t *testing.T) {
	actor := authz.Actor{UserID: uuid.New()}
	validReq := func() *dto.CreateUploadRequest {
		return &dto.CreateUploadRequest{ContentType: "image/png", SizeBytes: 2048}
	}

	t.Run("successful upload grant", func(t *testing.T) {
		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		uploadID := uuid.New()
		var storedKey, storedFinalKey string
		mockUploadRepo.On("Create", mock.Anything, mock.MatchedBy(func(p repos.CreateMediaUploadParams) bool {
			storedKey = p.ObjectKey
			storedFinalKey = p.FinalKey
			return p.OwnerID == actor.UserID &&
				p.Purpose == mediaupload.PurposeMenuItemImage
		})).Return(&ent.MediaUpload{ID: uploadID}, nil)

		now := time.Date(2026, time.March, 1, 8, 0, 0, 0, time.FixedZone("UTC+10", 10*60*60))
		result, err := service.CreateUpload(t.Context(), actor, mediaupload.PurposeMenuItemImage, validReq(), now)

		assert.NoError(t, err)
		assert.Equal(t, uploadID, result.UploadID)
		assert.Equal(t, "PUT", result.Upload.Method)
		assert.Equal(t, storedKey, result.Upload.ObjectKey)

		// The declared file is passed through to the provider to be bound
		// into the grant.
		if assert.Len(t, provider.grantReqs, 1) {
			assert.Equal(t, "image/png", provider.grantReqs[0].ContentType)
			assert.Equal(t, int64(2048), provider.grantReqs[0].SizeBytes)
		}

		const prefix = "uploads/"
		key := result.Upload.ObjectKey
		assert.True(t, strings.HasPrefix(key, prefix), "object key %q should start with %q", key, prefix)
		_, parseErr := uuid.Parse(strings.TrimPrefix(key, prefix))
		assert.NoError(t, parseErr, "object key %q should end with a UUID", key)

		// The final key is decided up front, dated by the upload's creation
		// time in UTC (08:00 UTC+10 on 1 March is still February in UTC).
		const finalDir = "media/2026/02/"
		assert.True(t, strings.HasPrefix(storedFinalKey, finalDir), "final key %q should start with %q", storedFinalKey, finalDir)
		_, parseErr = uuid.Parse(strings.TrimPrefix(storedFinalKey, finalDir))
		assert.NoError(t, parseErr, "final key %q should end with a UUID", storedFinalKey)

		assert.False(t, result.ExpiresAt.IsZero())
		mockUploadRepo.AssertExpectations(t)
	})

	t.Run("invalid purpose", func(t *testing.T) {
		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		result, err := service.CreateUpload(t.Context(), actor, mediaupload.Purpose("not_a_real_purpose"), validReq(), time.Now())

		assert.Nil(t, result)
		assert.ErrorIs(t, err, apperr.ErrInvalid)
		mockUploadRepo.AssertNotCalled(t, "Create")
	})

	rejectedRequests := []struct {
		name string
		req  *dto.CreateUploadRequest
	}{
		{name: "disallowed content type", req: &dto.CreateUploadRequest{ContentType: "image/svg+xml", SizeBytes: 2048}},
		{name: "size exceeds purpose limit", req: &dto.CreateUploadRequest{ContentType: "image/png", SizeBytes: 11 << 20}},
		{name: "non-positive size", req: &dto.CreateUploadRequest{ContentType: "image/png", SizeBytes: 0}},
	}
	for _, tt := range rejectedRequests {
		t.Run(tt.name+" is rejected before a grant is issued", func(t *testing.T) {
			mockUploadRepo := new(MockMediaUploadRepository)
			mockAssetRepo := new(MockMediaAssetRepository)
			provider := newFakeStorageProvider()
			service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

			result, err := service.CreateUpload(t.Context(), actor, mediaupload.PurposeMenuItemImage, tt.req, time.Now())

			assert.Nil(t, result)
			assert.ErrorIs(t, err, apperr.ErrInvalid)
			assert.Empty(t, provider.grantReqs)
			mockUploadRepo.AssertNotCalled(t, "Create")
		})
	}

	t.Run("storage provider fails to grant", func(t *testing.T) {
		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		provider.grantErr = assert.AnError
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		result, err := service.CreateUpload(t.Context(), actor, mediaupload.PurposeMenuItemImage, validReq(), time.Now())

		assert.Nil(t, result)
		assert.Error(t, err)
		mockUploadRepo.AssertNotCalled(t, "Create")
	})
}

// noopWriter stands in for a caller's field write in tests that only care
// about the media side: it writes nothing and displaces nothing.
func noopWriter(context.Context, uuid.UUID) (*uuid.UUID, error) { return nil, nil }

func TestMediaService_ConsumeUpload(t *testing.T) {
	newPendingUpload := func(actor authz.Actor, uploadID uuid.UUID, objectKey string) *ent.MediaUpload {
		return &ent.MediaUpload{
			ID:        uploadID,
			OwnerID:   actor.UserID,
			Purpose:   mediaupload.PurposeMenuItemImage,
			ObjectKey: objectKey,
			FinalKey:  "media/2026/10/" + uuid.NewString(),
			ExpiresAt: time.Now().Add(10 * time.Minute),
		}
	}

	// A foreign upload and an already-consumed one (its row is deleted on
	// consume) look the same: GetByID reports not found.
	t.Run("foreign or already-consumed upload is not found", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).
			Return(nil, apperr.NotFound("media upload %s", uploadID))

		result, err := service.ConsumeUpload(t.Context(), actor, uploadID, "", noopWriter)

		assert.Equal(t, uuid.Nil, result)
		assert.ErrorIs(t, err, apperr.ErrNotFound)
		mockUploadRepo.AssertNotCalled(t, "Consume")
	})

	t.Run("expired upload", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()
		objectKey := "media/" + actor.UserID.String() + "/" + uuid.NewString()

		upload := newPendingUpload(actor, uploadID, objectKey)
		upload.ExpiresAt = time.Now().Add(-time.Minute)

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).Return(upload, nil)

		result, err := service.ConsumeUpload(t.Context(), actor, uploadID, "", noopWriter)

		assert.Equal(t, uuid.Nil, result)
		assert.ErrorIs(t, err, apperr.ErrConflict)
		mockUploadRepo.AssertNotCalled(t, "Consume")
	})

	t.Run("missing object", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()
		objectKey := "media/" + actor.UserID.String() + "/" + uuid.NewString()

		upload := newPendingUpload(actor, uploadID, objectKey)

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider() // no object put for objectKey
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).Return(upload, nil)

		result, err := service.ConsumeUpload(t.Context(), actor, uploadID, "", noopWriter)

		assert.Equal(t, uuid.Nil, result)
		assert.ErrorIs(t, err, apperr.ErrConflict)
		mockUploadRepo.AssertNotCalled(t, "Consume")
	})

	t.Run("successful consumption", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()
		objectKey := "media/" + actor.UserID.String() + "/" + uuid.NewString()

		upload := newPendingUpload(actor, uploadID, objectKey)

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		provider.putObject(storage.ObjectKey(objectKey), storage.ObjectMetadata{
			SizeBytes:   2048,
			ContentType: "image/png",
		})
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).Return(upload, nil)

		assetID := uuid.New()
		var params repos.ConsumeMediaUploadParams
		mockUploadRepo.On("Consume", mock.Anything, actor.UserID, uploadID, mock.MatchedBy(func(p repos.ConsumeMediaUploadParams) bool {
			params = p
			return true
		})).Return(&ent.MediaAsset{ID: assetID, Status: mediaasset.StatusActive}, nil)

		result, err := service.ConsumeUpload(t.Context(), actor, uploadID, "", noopWriter)

		assert.NoError(t, err)
		assert.Equal(t, assetID, result)
		assert.Equal(t, "image/png", params.ContentType)
		assert.Equal(t, int64(2048), params.SizeBytes)
		mockUploadRepo.AssertExpectations(t)

		// The asset points at the upload's final key, never at the staging key
		// the presigned grant can still write to.
		assert.Equal(t, upload.FinalKey, params.StorageKey)
		finalMeta, copied := provider.objects[storage.ObjectKey(params.StorageKey)]
		assert.True(t, copied, "the staging object should have been copied to the final key")
		assert.Equal(t, "image/png", finalMeta.ContentType)

		// The staging object survives consume, so a caller whose transaction
		// rolls back can still retry.
		_, stagingKept := provider.objects[storage.ObjectKey(objectKey)]
		assert.True(t, stagingKept)
	})

	// A failed consume leaves its copy at the upload's final key rather than
	// deleting it: the retry overwrites that same key, so failures never
	// accumulate copies, and an upload that is never retried is left for the
	// expired-upload sweep.
	t.Run("retry after a failed consume reuses the same final key", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()
		objectKey := "uploads/" + uuid.NewString()

		upload := newPendingUpload(actor, uploadID, objectKey)

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		provider.putObject(storage.ObjectKey(objectKey), storage.ObjectMetadata{
			SizeBytes:   2048,
			ContentType: "image/png",
		})
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).Return(upload, nil)
		mockUploadRepo.On("Consume", mock.Anything, actor.UserID, uploadID, mock.Anything).
			Return(nil, assert.AnError).Once()

		result, err := service.ConsumeUpload(t.Context(), actor, uploadID, "", noopWriter)

		assert.Equal(t, uuid.Nil, result)
		assert.ErrorIs(t, err, assert.AnError)
		_, copyKept := provider.objects[storage.ObjectKey(upload.FinalKey)]
		assert.True(t, copyKept, "the copy should stay at the final key for a retry or the sweep")

		var params repos.ConsumeMediaUploadParams
		mockUploadRepo.On("Consume", mock.Anything, actor.UserID, uploadID, mock.MatchedBy(func(p repos.ConsumeMediaUploadParams) bool {
			params = p
			return true
		})).Return(&ent.MediaAsset{ID: uuid.New(), Status: mediaasset.StatusActive}, nil).Once()

		result, err = service.ConsumeUpload(t.Context(), actor, uploadID, "", noopWriter)

		assert.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, result)
		assert.Equal(t, upload.FinalKey, params.StorageKey)
		assert.Len(t, provider.objects, 2, "only the staging object and the one final copy should exist")
	})

	t.Run("write receives the created asset", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()
		objectKey := "uploads/" + uuid.NewString()

		upload := newPendingUpload(actor, uploadID, objectKey)

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		provider.putObject(storage.ObjectKey(objectKey), storage.ObjectMetadata{
			SizeBytes:   2048,
			ContentType: "image/png",
		})
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		assetID := uuid.New()
		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).Return(upload, nil)
		mockUploadRepo.On("Consume", mock.Anything, actor.UserID, uploadID, mock.Anything).
			Return(&ent.MediaAsset{ID: assetID, Status: mediaasset.StatusActive}, nil)

		var written *uuid.UUID
		result, err := service.ConsumeUpload(t.Context(), actor, uploadID, "", func(_ context.Context, newID uuid.UUID) (*uuid.UUID, error) {
			written = &newID
			return nil, nil
		})

		assert.NoError(t, err)
		assert.Equal(t, assetID, result)
		if assert.NotNil(t, written) {
			assert.Equal(t, assetID, *written)
		}
		mockAssetRepo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	})

	t.Run("replacing retires the displaced asset after commit", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()
		objectKey := "uploads/" + uuid.NewString()
		const oldKey = "media/2026/11/old"

		upload := newPendingUpload(actor, uploadID, objectKey)

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		provider.putObject(storage.ObjectKey(objectKey), storage.ObjectMetadata{SizeBytes: 2048, ContentType: "image/png"})
		provider.putObject(oldKey, storage.ObjectMetadata{SizeBytes: 1024, ContentType: "image/png"})
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		oldID := uuid.New()
		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).Return(upload, nil)
		mockUploadRepo.On("Consume", mock.Anything, actor.UserID, uploadID, mock.Anything).
			Return(&ent.MediaAsset{ID: uuid.New(), Status: mediaasset.StatusActive}, nil)
		mockAssetRepo.On("GetByID", mock.Anything, oldID).
			Return(&ent.MediaAsset{ID: oldID, StorageKey: oldKey, Status: mediaasset.StatusActive}, nil)
		mockAssetRepo.On("Delete", mock.Anything, oldID).Return(nil)

		_, err := service.ConsumeUpload(t.Context(), actor, uploadID, "", func(context.Context, uuid.UUID) (*uuid.UUID, error) {
			_, oldStored := provider.objects[oldKey]
			assert.True(t, oldStored, "the old object must survive until after the commit")
			return &oldID, nil
		})

		assert.NoError(t, err)
		mockAssetRepo.AssertExpectations(t)
		_, oldStored := provider.objects[oldKey]
		assert.False(t, oldStored, "the old object is deleted after the commit")
	})

	t.Run("failing to delete the displaced object does not fail the consume", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()
		objectKey := "uploads/" + uuid.NewString()
		const oldKey = "media/2026/11/old"

		upload := newPendingUpload(actor, uploadID, objectKey)

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		provider.putObject(storage.ObjectKey(objectKey), storage.ObjectMetadata{SizeBytes: 2048, ContentType: "image/png"})
		provider.deleteErr = errors.New("r2 unavailable")
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		newID, oldID := uuid.New(), uuid.New()
		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).Return(upload, nil)
		mockUploadRepo.On("Consume", mock.Anything, actor.UserID, uploadID, mock.Anything).
			Return(&ent.MediaAsset{ID: newID, Status: mediaasset.StatusActive}, nil)
		mockAssetRepo.On("GetByID", mock.Anything, oldID).
			Return(&ent.MediaAsset{ID: oldID, StorageKey: oldKey, Status: mediaasset.StatusActive}, nil)
		mockAssetRepo.On("Delete", mock.Anything, oldID).Return(nil)

		result, err := service.ConsumeUpload(t.Context(), actor, uploadID, "", func(context.Context, uuid.UUID) (*uuid.UUID, error) {
			return &oldID, nil
		})

		assert.NoError(t, err)
		assert.Equal(t, newID, result)
		mockAssetRepo.AssertExpectations(t)
	})

	t.Run("write failure fails the consume and keeps the copy for a retry", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()
		objectKey := "uploads/" + uuid.NewString()

		upload := newPendingUpload(actor, uploadID, objectKey)

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		provider.putObject(storage.ObjectKey(objectKey), storage.ObjectMetadata{
			SizeBytes:   2048,
			ContentType: "image/png",
		})
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).Return(upload, nil)
		mockUploadRepo.On("Consume", mock.Anything, actor.UserID, uploadID, mock.Anything).
			Return(&ent.MediaAsset{ID: uuid.New(), Status: mediaasset.StatusActive}, nil)

		writeErr := errors.New("write failed")
		result, err := service.ConsumeUpload(t.Context(), actor, uploadID, "", func(context.Context, uuid.UUID) (*uuid.UUID, error) {
			return nil, writeErr
		})

		assert.Equal(t, uuid.Nil, result)
		assert.ErrorIs(t, err, writeErr)
		mockAssetRepo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
		_, stagingKept := provider.objects[storage.ObjectKey(objectKey)]
		assert.True(t, stagingKept)
		_, copyKept := provider.objects[storage.ObjectKey(upload.FinalKey)]
		assert.True(t, copyKept)
	})

	t.Run("matching expected purpose succeeds", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()
		objectKey := "media/" + actor.UserID.String() + "/" + uuid.NewString()

		upload := newPendingUpload(actor, uploadID, objectKey)
		upload.Purpose = mediaupload.PurposeRestaurantLogo

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		provider.putObject(storage.ObjectKey(objectKey), storage.ObjectMetadata{
			SizeBytes:   2048,
			ContentType: "image/png",
		})
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).Return(upload, nil)
		mockUploadRepo.On("Consume", mock.Anything, actor.UserID, uploadID, mock.Anything).
			Return(&ent.MediaAsset{ID: uuid.New(), Status: mediaasset.StatusActive}, nil)

		result, err := service.ConsumeUpload(t.Context(), actor, uploadID, mediaupload.PurposeRestaurantLogo, noopWriter)

		assert.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, result)
		mockUploadRepo.AssertExpectations(t)
	})

	t.Run("mismatched expected purpose is rejected before touching storage", func(t *testing.T) {
		actor := authz.Actor{UserID: uuid.New()}
		uploadID := uuid.New()
		objectKey := "media/" + actor.UserID.String() + "/" + uuid.NewString()

		// Upload session was created for menu_item_image (10 MiB cap), but
		// the caller wants to attach it as a restaurant_logo (5 MiB cap) —
		// this must be rejected without ever consulting the storage
		// provider, since it's a caller-side mismatch, not anything about
		// the object itself.
		upload := newPendingUpload(actor, uploadID, objectKey)

		mockUploadRepo := new(MockMediaUploadRepository)
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider() // no object put — proves StatObject is never called
		service := NewMediaService(noopTransactor{}, mockUploadRepo, mockAssetRepo, provider, 15*time.Minute)

		mockUploadRepo.On("GetByID", mock.Anything, actor.UserID, uploadID).Return(upload, nil)

		result, err := service.ConsumeUpload(t.Context(), actor, uploadID, mediaupload.PurposeRestaurantLogo, noopWriter)

		assert.Equal(t, uuid.Nil, result)
		assert.ErrorIs(t, err, apperr.ErrInvalid)
		mockUploadRepo.AssertNotCalled(t, "Consume")
	})
}

func TestMediaService_DeleteAndDetachAsset(t *testing.T) {
	const storageKey = "media/2026/12/asset"

	setup := func() (*MockMediaAssetRepository, *fakeStorageProvider, MediaService, uuid.UUID) {
		mockAssetRepo := new(MockMediaAssetRepository)
		provider := newFakeStorageProvider()
		provider.putObject(storageKey, storage.ObjectMetadata{ContentType: "image/png", SizeBytes: 2048})
		service := NewMediaService(noopTransactor{}, new(MockMediaUploadRepository), mockAssetRepo, provider, 15*time.Minute)
		return mockAssetRepo, provider, service, uuid.New()
	}
	activeAsset := func(id uuid.UUID) *ent.MediaAsset {
		return &ent.MediaAsset{ID: id, StorageKey: storageKey, Status: mediaasset.StatusActive}
	}

	t.Run("deletes the file, then marks the asset deleted and detaches it", func(t *testing.T) {
		mockAssetRepo, provider, service, assetID := setup()
		mockAssetRepo.On("GetByID", mock.Anything, assetID).Return(activeAsset(assetID), nil)
		mockAssetRepo.On("Delete", mock.Anything, assetID).
			Run(func(mock.Arguments) { assert.Empty(t, provider.objects, "the file must be deleted first") }).
			Return(nil)
		detached := false

		err := service.DeleteAndDetachAsset(t.Context(), assetID, func(context.Context) error {
			detached = true
			return nil
		})

		assert.NoError(t, err)
		assert.True(t, detached)
		mockAssetRepo.AssertExpectations(t)
	})

	t.Run("storage failure changes nothing and doesn't look like a missing resource", func(t *testing.T) {
		mockAssetRepo, provider, service, assetID := setup()
		provider.deleteErr = apperr.NotFound("bucket")
		mockAssetRepo.On("GetByID", mock.Anything, assetID).Return(activeAsset(assetID), nil)

		err := service.DeleteAndDetachAsset(t.Context(), assetID, func(context.Context) error {
			t.Error("detach must not run when storage fails")
			return nil
		})

		assert.Error(t, err)
		assert.NotErrorIs(t, err, apperr.ErrNotFound)
		mockAssetRepo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	})

	t.Run("detach failure after the file is gone can be retried", func(t *testing.T) {
		mockAssetRepo, _, service, assetID := setup()
		// The rollback leaves the asset active, so the retry finds it again.
		mockAssetRepo.On("GetByID", mock.Anything, assetID).Return(activeAsset(assetID), nil)
		mockAssetRepo.On("Delete", mock.Anything, assetID).Return(nil)
		errDetach := errors.New("database unavailable")

		assert.ErrorIs(t, service.DeleteAndDetachAsset(t.Context(), assetID, func(context.Context) error { return errDetach }), errDetach)
		assert.NoError(t, service.DeleteAndDetachAsset(t.Context(), assetID, func(context.Context) error { return nil }))
	})

	t.Run("an already deleted asset is still detached", func(t *testing.T) {
		mockAssetRepo, _, service, assetID := setup()
		notFound := apperr.NotFound("media asset %s", assetID)
		mockAssetRepo.On("GetByID", mock.Anything, assetID).Return(nil, notFound)
		mockAssetRepo.On("Delete", mock.Anything, assetID).Return(notFound)
		detached := false

		err := service.DeleteAndDetachAsset(t.Context(), assetID, func(context.Context) error {
			detached = true
			return nil
		})

		assert.NoError(t, err)
		assert.True(t, detached)
	})

	t.Run("a cancelled request does not interrupt the delete", func(t *testing.T) {
		mockAssetRepo, _, service, assetID := setup()
		mockAssetRepo.On("GetByID", mock.Anything, assetID).Return(activeAsset(assetID), nil)
		mockAssetRepo.On("Delete", mock.Anything, assetID).Return(nil)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		assert.NoError(t, service.DeleteAndDetachAsset(ctx, assetID, func(ctx context.Context) error { return ctx.Err() }))
	})
}
