package services

import (
	"context"

	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
)

type ModifierService interface {
	Create(ctx context.Context, actor authz.Actor, req *dto.CreateModifierRequest) (*dto.Modifier, error)
	List(ctx context.Context, actor authz.Actor, restaurantID uuid.UUID) ([]*dto.Modifier, error)
	GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.Modifier, error)
	Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateModifierRequest) (*dto.Modifier, error)
	Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error
	CreateOption(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.CreateModifierOptionRequest) (*dto.ModifierOption, error)
	UpdateOption(ctx context.Context, actor authz.Actor, id uuid.UUID, optionID uuid.UUID, req *dto.UpdateModifierOptionRequest) (*dto.ModifierOption, error)
	DeleteOption(ctx context.Context, actor authz.Actor, id uuid.UUID, optionID uuid.UUID) error
}

type modifierService struct {
	transactor        repos.Transactor
	repo              repos.ModifierRepository
	optionRepo        repos.ModifierOptionRepository
	restaurantService RestaurantService
}

func NewModifierService(transactor repos.Transactor, repo repos.ModifierRepository, optionRepo repos.ModifierOptionRepository, restaurantService RestaurantService) ModifierService {
	return &modifierService{
		transactor:        transactor,
		repo:              repo,
		optionRepo:        optionRepo,
		restaurantService: restaurantService,
	}
}

func (s *modifierService) Create(ctx context.Context, actor authz.Actor, req *dto.CreateModifierRequest) (*dto.Modifier, error) {
	if err := s.restaurantService.AuthorizeOwnership(ctx, actor, req.RestaurantID); err != nil {
		return nil, err
	}

	return s.repo.Create(ctx, req)
}

func (s *modifierService) List(ctx context.Context, actor authz.Actor, restaurantID uuid.UUID) ([]*dto.Modifier, error) {
	if err := s.restaurantService.AuthorizeOwnership(ctx, actor, restaurantID); err != nil {
		return nil, err
	}

	return s.repo.List(ctx, restaurantID)
}

func (s *modifierService) GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.Modifier, error) {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, resource.RestaurantID, id)
}

func (s *modifierService) Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateModifierRequest) (*dto.Modifier, error) {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	return s.repo.Update(ctx, resource.RestaurantID, id, req)
}

func (s *modifierService) Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return err
	}

	return s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.optionRepo.DeleteByModifier(ctx, resource.RestaurantID, id); err != nil {
			return err
		}
		return s.repo.Delete(ctx, resource.RestaurantID, id)
	})
}

func (s *modifierService) CreateOption(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.CreateModifierOptionRequest) (*dto.ModifierOption, error) {
	if _, err := s.authorize(ctx, actor, id); err != nil {
		return nil, err
	}

	return s.optionRepo.Create(ctx, id, req)
}

func (s *modifierService) UpdateOption(ctx context.Context, actor authz.Actor, id uuid.UUID, optionID uuid.UUID, req *dto.UpdateModifierOptionRequest) (*dto.ModifierOption, error) {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	return s.optionRepo.Update(ctx, resource.RestaurantID, id, optionID, req)
}

func (s *modifierService) DeleteOption(ctx context.Context, actor authz.Actor, id uuid.UUID, optionID uuid.UUID) error {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return err
	}

	return s.optionRepo.Delete(ctx, resource.RestaurantID, id, optionID)
}

func (s *modifierService) authorize(ctx context.Context, actor authz.Actor, id uuid.UUID) (authz.Resource, error) {
	resource, err := s.repo.GetAuthorizationResource(ctx, id)
	if err != nil {
		return authz.Resource{}, err
	}

	if err := authz.Authorize(actor, resource); err != nil {
		return authz.Resource{}, err
	}
	return resource, nil
}
