package services

import (
	"context"
	"errors"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
)

type ModifierOptionService interface {
	Create(ctx context.Context, actor authz.Actor, req *dto.CreateModifierOptionRequest) (*dto.ModifierOption, error)
	List(ctx context.Context, actor authz.Actor, modifierID uuid.UUID) ([]*dto.ModifierOption, error)
	GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.ModifierOption, error)
	Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateModifierOptionRequest) (*dto.ModifierOption, error)
	Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error
}

type modifierOptionService struct {
	repo         repos.ModifierOptionRepository
	modifierRepo repos.ModifierRepository
}

func NewModifierOptionService(repo repos.ModifierOptionRepository, modifierRepo repos.ModifierRepository) ModifierOptionService {
	return &modifierOptionService{
		repo:         repo,
		modifierRepo: modifierRepo,
	}
}

func (s *modifierOptionService) Create(ctx context.Context, actor authz.Actor, req *dto.CreateModifierOptionRequest) (*dto.ModifierOption, error) {
	if _, err := s.authorizeModifier(ctx, actor, req.ModifierID); err != nil {
		return nil, err
	}

	return s.repo.Create(ctx, req)
}

func (s *modifierOptionService) List(ctx context.Context, actor authz.Actor, modifierID uuid.UUID) ([]*dto.ModifierOption, error) {
	resource, err := s.authorizeModifier(ctx, actor, modifierID)
	if err != nil {
		return nil, err
	}

	return s.repo.List(ctx, resource.RestaurantID, modifierID)
}

// authorizeModifier checks access to the parent modifier, for operations where
// there is no option yet to check.
func (s *modifierOptionService) authorizeModifier(ctx context.Context, actor authz.Actor, modifierID uuid.UUID) (authz.Resource, error) {
	resource, err := s.modifierRepo.GetAuthorizationResource(ctx, modifierID)
	if err != nil {
		return authz.Resource{}, err
	}

	if err := authz.Authorize(actor, resource); err != nil {
		return authz.Resource{}, err
	}
	return resource, nil
}

func (s *modifierOptionService) GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.ModifierOption, error) {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, resource.RestaurantID, id)
}

func (s *modifierOptionService) Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateModifierOptionRequest) (*dto.ModifierOption, error) {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	if err := s.validateModifierOwner(ctx, resource.RestaurantID, req.ModifierID); err != nil {
		return nil, err
	}

	return s.repo.Update(ctx, resource.RestaurantID, id, req)
}

func (s *modifierOptionService) validateModifierOwner(ctx context.Context, restaurantID uuid.UUID, modifierID *uuid.UUID) error {
	if modifierID == nil {
		return nil
	}

	_, err := s.modifierRepo.GetByID(ctx, restaurantID, *modifierID)
	if errors.Is(err, apperr.ErrNotFound) {
		return apperr.Invalid("modifier %s does not exist in this restaurant", *modifierID)
	}
	return err
}

func (s *modifierOptionService) Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return err
	}

	return s.repo.Delete(ctx, resource.RestaurantID, id)
}

func (s *modifierOptionService) authorize(ctx context.Context, actor authz.Actor, id uuid.UUID) (authz.Resource, error) {
	resource, err := s.repo.GetAuthorizationResource(ctx, id)
	if err != nil {
		return authz.Resource{}, err
	}

	if err := authz.Authorize(actor, resource); err != nil {
		return authz.Resource{}, err
	}
	return resource, nil
}
