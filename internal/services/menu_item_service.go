package services

import (
	"context"
	"errors"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent/mediaupload"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/Jiruu246/rms/pkg/pagination"
	"github.com/google/uuid"
)

// menuItemImageSlotPurposes declares which upload purpose each menu item image
// slot accepts. The shared flow lives in media_slots.go.
var menuItemImageSlotPurposes = map[dto.MenuItemImageSlot]mediaupload.Purpose{
	dto.MenuItemImageSlotMain: mediaupload.PurposeMenuItemImage,
}

type MenuItemService interface {
	Create(ctx context.Context, actor authz.Actor, req *dto.CreateMenuItemRequest) (*dto.MenuItem, error)
	List(ctx context.Context, actor authz.Actor, restaurantID uuid.UUID, req pagination.PageRequest) (*pagination.PageResponse[*dto.MenuItemListItem], error)
	GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.MenuItem, error)
	Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateMenuItemRequest) (*dto.MenuItem, error)
	Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error
	CreateImageUpload(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.MenuItemImageSlot, req *dto.CreateUploadRequest) (*dto.CreateUploadResult, error)
	UpdateImage(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.MenuItemImageSlot, uploadID uuid.UUID) (*dto.MenuItem, error)
	ClearImage(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.MenuItemImageSlot) (*dto.MenuItem, error)
}

type menuItemService struct {
	repo              repos.MenuItemRepository
	categoryRepo      repos.CategoryRepository
	restaurantService RestaurantService
	mediaService      MediaService
	images            mediaSlots[dto.MenuItemImageSlot, *dto.MenuItem]
}

func NewMenuItemService(repo repos.MenuItemRepository, categoryRepo repos.CategoryRepository, restaurantService RestaurantService, mediaService MediaService) MenuItemService {
	s := &menuItemService{
		repo:              repo,
		categoryRepo:      categoryRepo,
		restaurantService: restaurantService,
		mediaService:      mediaService,
	}
	s.images = mediaSlots[dto.MenuItemImageSlot, *dto.MenuItem]{
		media:    mediaService,
		purposes: menuItemImageSlotPurposes,
		authorize: func(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
			_, err := s.authorize(ctx, actor, id)
			return err
		},
		swap:   repo.SwapImage,
		reload: s.reload,
	}
	return s
}

// reload re-reads an item the actor has already been authorized for. The media
// flow only knows the item's id, so its restaurant is looked up again.
func (s *menuItemService) reload(ctx context.Context, id uuid.UUID) (*dto.MenuItem, error) {
	resource, err := s.repo.GetAuthorizationResource(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, resource.RestaurantID, id)
}

// Create requires the actor to own the target restaurant, since the item does
// not exist yet and so has no resource of its own to check.
func (s *menuItemService) Create(ctx context.Context, actor authz.Actor, req *dto.CreateMenuItemRequest) (*dto.MenuItem, error) {
	if err := s.restaurantService.AuthorizeOwnership(ctx, actor, req.RestaurantID); err != nil {
		return nil, err
	}

	if err := s.validateCategoryOwner(ctx, req.RestaurantID, req.CategoryID); err != nil {
		return nil, err
	}

	return s.repo.Create(ctx, req)
}

func (s *menuItemService) validateCategoryOwner(ctx context.Context, restaurantID uuid.UUID, categoryID *uuid.UUID) error {
	if categoryID == nil {
		return nil
	}

	_, err := s.categoryRepo.GetByID(ctx, restaurantID, *categoryID)
	if errors.Is(err, apperr.ErrNotFound) {
		return apperr.Invalid("category %s does not exist in this restaurant", *categoryID)
	}
	return err
}

func (s *menuItemService) List(ctx context.Context, actor authz.Actor, restaurantID uuid.UUID, req pagination.PageRequest) (*pagination.PageResponse[*dto.MenuItemListItem], error) {
	if err := s.restaurantService.AuthorizeOwnership(ctx, actor, restaurantID); err != nil {
		return nil, err
	}

	return s.repo.List(ctx, restaurantID, req)
}

func (s *menuItemService) GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.MenuItem, error) {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, resource.RestaurantID, id)
}

func (s *menuItemService) Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateMenuItemRequest) (*dto.MenuItem, error) {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	if err := s.validateCategoryOwner(ctx, resource.RestaurantID, req.CategoryID.Value); err != nil {
		return nil, err
	}

	return s.repo.Update(ctx, resource.RestaurantID, id, req)
}

// Delete removes the item and its image together: if either database write
// fails, both roll back. The image's file is deleted after that commits, and a
// failure there is only logged, so a storage outage can't block a deletion.
func (s *menuItemService) Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return err
	}

	return s.mediaService.ClearMedia(ctx, func(ctx context.Context, _ *uuid.UUID) (*uuid.UUID, error) {
		return s.repo.Delete(ctx, resource.RestaurantID, id)
	})
}

func (s *menuItemService) CreateImageUpload(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.MenuItemImageSlot, req *dto.CreateUploadRequest) (*dto.CreateUploadResult, error) {
	return s.images.CreateUpload(ctx, actor, id, slot, req)
}

func (s *menuItemService) UpdateImage(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.MenuItemImageSlot, uploadID uuid.UUID) (*dto.MenuItem, error) {
	return s.images.Attach(ctx, actor, id, slot, uploadID)
}

func (s *menuItemService) ClearImage(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.MenuItemImageSlot) (*dto.MenuItem, error) {
	return s.images.Clear(ctx, actor, id, slot)
}

func (s *menuItemService) authorize(ctx context.Context, actor authz.Actor, id uuid.UUID) (authz.Resource, error) {
	resource, err := s.repo.GetAuthorizationResource(ctx, id)
	if err != nil {
		return authz.Resource{}, err
	}

	if err := authz.Authorize(actor, resource); err != nil {
		return authz.Resource{}, err
	}
	return resource, nil
}
