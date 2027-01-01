package services

import (
	"context"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
)

type AreaService interface {
	Create(ctx context.Context, actor authz.Actor, req *dto.CreateAreaRequest) (*dto.Area, error)
	List(ctx context.Context, actor authz.Actor, restaurantID uuid.UUID) ([]*dto.Area, error)
	GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.Area, error)
	Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateAreaRequest) (*dto.Area, error)
	Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error
}

type areaService struct {
	transactor        repos.Transactor
	repo              repos.AreaRepository
	restaurantService RestaurantService
}

func NewAreaService(transactor repos.Transactor, repo repos.AreaRepository, restaurantService RestaurantService) AreaService {
	return &areaService{
		transactor:        transactor,
		repo:              repo,
		restaurantService: restaurantService,
	}
}

func (s *areaService) Create(ctx context.Context, actor authz.Actor, req *dto.CreateAreaRequest) (*dto.Area, error) {
	if err := s.restaurantService.AuthorizeOwnership(ctx, actor, req.RestaurantID); err != nil {
		return nil, err
	}

	return s.repo.Create(ctx, req)
}

func (s *areaService) List(ctx context.Context, actor authz.Actor, restaurantID uuid.UUID) ([]*dto.Area, error) {
	if err := s.restaurantService.AuthorizeOwnership(ctx, actor, restaurantID); err != nil {
		return nil, err
	}

	return s.repo.List(ctx, restaurantID)
}

func (s *areaService) GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.Area, error) {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, resource.RestaurantID, id)
}

func (s *areaService) Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateAreaRequest) (*dto.Area, error) {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	return s.repo.Update(ctx, resource.RestaurantID, id, req)
}

func (s *areaService) Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return err
	}

	return s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		// First, because it waits for tables being added (see
		// AreaRepository.LockForNewTable), so the check below sees them.
		if err := s.repo.Delete(ctx, resource.RestaurantID, id); err != nil {
			return err
		}
		hasTables, err := s.repo.HasTables(ctx, id)
		if err != nil {
			return err
		}
		if hasTables {
			return apperr.Conflict("area still has tables; move or delete them first")
		}
		return nil
	})
}

func (s *areaService) authorize(ctx context.Context, actor authz.Actor, id uuid.UUID) (authz.Resource, error) {
	resource, err := s.repo.GetAuthorizationResource(ctx, id)
	if err != nil {
		return authz.Resource{}, err
	}

	if err := authz.Authorize(actor, resource); err != nil {
		return authz.Resource{}, err
	}
	return resource, nil
}
