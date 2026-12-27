package services

import (
	"context"

	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/Jiruu246/rms/pkg/pagination"
	"github.com/google/uuid"
)

const (
	ActionCreateMenuItem authz.Action = "menu_item:create"
	ActionReadMenuItem   authz.Action = "menu_item:read"
	ActionUpdateMenuItem authz.Action = "menu_item:update"
	ActionDeleteMenuItem authz.Action = "menu_item:delete"
)

type MenuItemService interface {
	Create(ctx context.Context, actor authz.Actor, req *dto.CreateMenuItemRequest) (*dto.MenuItem, error)
	List(ctx context.Context, actor authz.Actor, restaurantID uuid.UUID, req pagination.PageRequest) (*pagination.PageResponse[*dto.MenuItemListItem], error)
	GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.MenuItem, error)
	Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateMenuItemRequest) (*dto.MenuItem, error)
	Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error
}

type menuItemService struct {
	repo              repos.MenuItemRepository
	restaurantService RestaurantService
	authorizer        authz.Authorizer
}

func NewMenuItemService(repo repos.MenuItemRepository, restaurantService RestaurantService) MenuItemService {
	return &menuItemService{
		repo:              repo,
		restaurantService: restaurantService,
		authorizer:        authz.NewPolicyAuthorizer(),
	}
}

// Create requires the actor to own the target restaurant, since the item does
// not exist yet and so has no resource of its own to check.
func (s *menuItemService) Create(ctx context.Context, actor authz.Actor, req *dto.CreateMenuItemRequest) (*dto.MenuItem, error) {
	if err := s.restaurantService.AuthorizeOwnership(ctx, actor, ActionCreateMenuItem, req.RestaurantID); err != nil {
		return nil, err
	}

	return s.repo.Create(ctx, req)
}

func (s *menuItemService) List(ctx context.Context, actor authz.Actor, restaurantID uuid.UUID, req pagination.PageRequest) (*pagination.PageResponse[*dto.MenuItemListItem], error) {
	if err := s.restaurantService.AuthorizeOwnership(ctx, actor, ActionReadMenuItem, restaurantID); err != nil {
		return nil, err
	}

	return s.repo.List(ctx, restaurantID, req)
}

func (s *menuItemService) GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.MenuItem, error) {
	resource, err := s.authorize(ctx, actor, ActionReadMenuItem, id)
	if err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, resource.RestaurantID, id)
}

func (s *menuItemService) Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateMenuItemRequest) (*dto.MenuItem, error) {
	resource, err := s.authorize(ctx, actor, ActionUpdateMenuItem, id)
	if err != nil {
		return nil, err
	}

	return s.repo.Update(ctx, resource.RestaurantID, id, req)
}

func (s *menuItemService) Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
	resource, err := s.authorize(ctx, actor, ActionDeleteMenuItem, id)
	if err != nil {
		return err
	}

	return s.repo.Delete(ctx, resource.RestaurantID, id)
}

func (s *menuItemService) authorize(ctx context.Context, actor authz.Actor, action authz.Action, id uuid.UUID) (authz.Resource, error) {
	resource, err := s.repo.GetAuthorizationResource(ctx, id)
	if err != nil {
		return authz.Resource{}, err
	}

	if _, err := s.authorizer.Authorize(ctx, authz.Request{
		Actor:    actor,
		Action:   action,
		Resource: resource,
	}); err != nil {
		return authz.Resource{}, err
	}
	return resource, nil
}
