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

	return repos.WithinTxResult(ctx, s.transactor, func(ctx context.Context) (*dto.Modifier, error) {
		modifierId, err := s.repo.Create(ctx, req)
		if err != nil {
			return nil, err
		}
		if err := s.optionRepo.ReplaceByModifier(ctx, req.RestaurantID, modifierId, req.Options); err != nil {
			return nil, err
		}
		return s.repo.GetByID(ctx, req.RestaurantID, modifierId)
	})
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

	return repos.WithinTxResult(ctx, s.transactor, func(ctx context.Context) (*dto.Modifier, error) {
		// First, because it locks the modifier: two saves can't mix their options.
		if err := s.repo.Update(ctx, resource.RestaurantID, id, req); err != nil {
			return nil, err
		}
		if req.Options != nil {
			if err := s.optionRepo.ReplaceByModifier(ctx, resource.RestaurantID, id, req.Options); err != nil {
				return nil, err
			}
		}
		return s.repo.GetByID(ctx, resource.RestaurantID, id)
	})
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
