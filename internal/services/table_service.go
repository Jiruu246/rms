package services

import (
	"context"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
)

type TableService interface {
	Create(ctx context.Context, actor authz.Actor, req *dto.CreateTableRequest) (*dto.Table, error)
	List(ctx context.Context, actor authz.Actor, restaurantID uuid.UUID, areaID *uuid.UUID) ([]*dto.Table, error)
	GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.Table, error)
	Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateTableRequest) (*dto.Table, error)
	Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error
}

type tableService struct {
	transactor        repos.Transactor
	repo              repos.TableRepository
	areaRepo          repos.AreaRepository
	restaurantService RestaurantService
}

func NewTableService(transactor repos.Transactor, repo repos.TableRepository, areaRepo repos.AreaRepository, restaurantService RestaurantService) TableService {
	return &tableService{
		transactor:        transactor,
		repo:              repo,
		areaRepo:          areaRepo,
		restaurantService: restaurantService,
	}
}

// Create authorizes against the area, since the table doesn't exist yet.
func (s *tableService) Create(ctx context.Context, actor authz.Actor, req *dto.CreateTableRequest) (*dto.Table, error) {
	resource, err := s.areaRepo.GetAuthorizationResource(ctx, req.AreaID)
	if err != nil {
		return nil, err
	}
	if err := authz.Authorize(actor, resource); err != nil {
		return nil, err
	}

	return repos.WithinTxResult(ctx, s.transactor, func(ctx context.Context) (*dto.Table, error) {
		if err := s.areaRepo.LockForNewTable(ctx, resource.RestaurantID, req.AreaID); err != nil {
			return nil, err
		}
		return s.repo.Create(ctx, req)
	})
}

func (s *tableService) List(ctx context.Context, actor authz.Actor, restaurantID uuid.UUID, areaID *uuid.UUID) ([]*dto.Table, error) {
	if err := s.restaurantService.AuthorizeOwnership(ctx, actor, restaurantID); err != nil {
		return nil, err
	}

	return s.repo.List(ctx, restaurantID, areaID)
}

func (s *tableService) GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.Table, error) {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, resource.RestaurantID, id)
}

func (s *tableService) Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateTableRequest) (*dto.Table, error) {
	// The validate tags can't see inside Nullable.
	if req.Capacity.Value != nil && *req.Capacity.Value < 1 {
		return nil, apperr.Invalid("capacity must be at least 1")
	}

	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	return repos.WithinTxResult(ctx, s.transactor, func(ctx context.Context) (*dto.Table, error) {
		if req.AreaID != nil {
			// Scoped to the table's restaurant, so it can't move to another one.
			if err := s.areaRepo.LockForNewTable(ctx, resource.RestaurantID, *req.AreaID); err != nil {
				return nil, err
			}
		}
		return s.repo.Update(ctx, resource.RestaurantID, id, req)
	})
}

func (s *tableService) Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
	resource, err := s.authorize(ctx, actor, id)
	if err != nil {
		return err
	}

	return s.repo.Delete(ctx, resource.RestaurantID, id)
}

func (s *tableService) authorize(ctx context.Context, actor authz.Actor, id uuid.UUID) (authz.Resource, error) {
	resource, err := s.repo.GetAuthorizationResource(ctx, id)
	if err != nil {
		return authz.Resource{}, err
	}

	if err := authz.Authorize(actor, resource); err != nil {
		return authz.Resource{}, err
	}
	return resource, nil
}
