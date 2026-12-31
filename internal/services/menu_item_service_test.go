package services

import (
	"context"
	"errors"
	"testing"

	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// fakeMenuItemRepo holds one item with an image. Methods that aren't
// overridden panic through the nil embedded interface.
type fakeMenuItemRepo struct {
	repos.MenuItemRepository
	resource  authz.Resource
	imageID   *uuid.UUID
	deleted   bool
	deleteErr error
}

func (r *fakeMenuItemRepo) GetAuthorizationResource(context.Context, uuid.UUID) (authz.Resource, error) {
	return r.resource, nil
}

func (r *fakeMenuItemRepo) GetByID(_ context.Context, _ uuid.UUID, id uuid.UUID, _ ...repos.MenuItemQueryOptions) (*dto.MenuItem, error) {
	return &dto.MenuItem{ID: id}, nil
}

func (r *fakeMenuItemRepo) GetImageAssetID(context.Context, uuid.UUID, dto.MenuItemImageSlot) (*uuid.UUID, error) {
	return r.imageID, nil
}

func (r *fakeMenuItemRepo) SwapImage(_ context.Context, _ uuid.UUID, _ dto.MenuItemImageSlot, assetID *uuid.UUID) (*uuid.UUID, error) {
	previous := r.imageID
	r.imageID = assetID
	return previous, nil
}

func (r *fakeMenuItemRepo) Delete(context.Context, uuid.UUID, uuid.UUID) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	r.deleted = true
	return nil
}

func TestMenuItemService_Delete(t *testing.T) {
	owner := authz.Actor{UserID: uuid.New()}
	setup := func(clearErr error) (*fakeMenuItemRepo, MenuItemService) {
		imageID := uuid.New()
		repo := &fakeMenuItemRepo{
			resource: authz.Resource{RestaurantID: uuid.New(), OwnerUserID: owner.UserID},
			imageID:  &imageID,
		}
		media := new(MockMediaService)
		media.On("DeleteAndDetachAsset", mock.Anything, mock.Anything).Return(clearErr)
		return repo, NewMenuItemService(repo, nil, nil, nil, media)
	}

	t.Run("item delete fails after image is cleared, retry succeeds", func(t *testing.T) {
		repo, service := setup(nil)
		itemID := uuid.New()

		repo.deleteErr = errors.New("database unavailable")
		assert.ErrorIs(t, service.Delete(t.Context(), owner, itemID), repo.deleteErr)
		assert.Nil(t, repo.imageID)
		assert.False(t, repo.deleted)

		repo.deleteErr = nil
		assert.NoError(t, service.Delete(t.Context(), owner, itemID))
		assert.True(t, repo.deleted)
	})

	t.Run("image clear failure keeps the item", func(t *testing.T) {
		errClear := errors.New("storage unavailable")
		repo, service := setup(errClear)

		assert.ErrorIs(t, service.Delete(t.Context(), owner, uuid.New()), errClear)
		assert.False(t, repo.deleted)
	})
}
