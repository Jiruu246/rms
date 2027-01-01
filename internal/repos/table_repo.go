package repos

import (
	"context"
	"fmt"
	"time"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/area"
	"github.com/Jiruu246/rms/internal/ent/diningtable"
	"github.com/Jiruu246/rms/internal/ent/predicate"
	"github.com/Jiruu246/rms/internal/ent/restaurant"
	"github.com/google/uuid"
)

type TableRepository interface {
	Create(ctx context.Context, req *dto.CreateTableRequest) (*dto.Table, error)
	List(ctx context.Context, restaurantID uuid.UUID, areaID *uuid.UUID) ([]*dto.Table, error)
	GetByID(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) (*dto.Table, error)
	Update(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, req *dto.UpdateTableRequest) (*dto.Table, error)
	Delete(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error
	GetAuthorizationResource(ctx context.Context, id uuid.UUID) (authz.Resource, error)
}

type tableRepository struct {
	client *ent.Client
}

func NewEntTableRepository(client *ent.Client) TableRepository {
	return &tableRepository{client: client}
}

// liveTableOf matches the restaurant's tables that aren't deleted.
func liveTableOf(restaurantID uuid.UUID) predicate.DiningTable {
	return diningtable.And(
		diningtable.DeletedAtIsNil(),
		diningtable.HasAreaWith(area.RestaurantIDEQ(restaurantID)),
	)
}

// Create doesn't check the area. Call AreaRepository.LockForNewTable first, in
// the same transaction.
func (r *tableRepository) Create(ctx context.Context, req *dto.CreateTableRequest) (*dto.Table, error) {
	created, err := clientFromContext(ctx, r.client).DiningTable.Create().
		SetName(req.Name).
		SetNillableCapacity(req.Capacity).
		SetDisplayOrder(req.DisplayOrder).
		SetNillableIsActive(req.IsActive).
		SetAreaID(req.AreaID).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create table: %w", err)
	}
	return mapToTable(created), nil
}

func (r *tableRepository) List(ctx context.Context, restaurantID uuid.UUID, areaID *uuid.UUID) ([]*dto.Table, error) {
	query := clientFromContext(ctx, r.client).DiningTable.Query().
		Where(liveTableOf(restaurantID)).
		Order(ent.Asc(diningtable.FieldDisplayOrder, diningtable.FieldName, diningtable.FieldID))
	if areaID != nil {
		query.Where(diningtable.AreaIDEQ(*areaID))
	}

	tables, err := query.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get tables: %w", err)
	}
	responses := make([]*dto.Table, 0, len(tables))
	for _, t := range tables {
		responses = append(responses, mapToTable(t))
	}
	return responses, nil
}

func (r *tableRepository) GetByID(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) (*dto.Table, error) {
	t, err := clientFromContext(ctx, r.client).DiningTable.Query().
		Where(diningtable.IDEQ(id), liveTableOf(restaurantID)).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("table %s", id)
		}
		return nil, fmt.Errorf("failed to get table: %w", err)
	}
	return mapToTable(t), nil
}

// Update doesn't check a new area. Call AreaRepository.LockForNewTable first,
// in the same transaction.
func (r *tableRepository) Update(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, req *dto.UpdateTableRequest) (*dto.Table, error) {
	update := clientFromContext(ctx, r.client).DiningTable.UpdateOneID(id).
		Where(liveTableOf(restaurantID)).
		SetNillableName(req.Name).
		SetNillableDisplayOrder(req.DisplayOrder).
		SetNillableIsActive(req.IsActive).
		SetNillableAreaID(req.AreaID)
	if req.Capacity.Set {
		if req.Capacity.Value != nil {
			update.SetCapacity(*req.Capacity.Value)
		} else {
			update.ClearCapacity()
		}
	}

	updated, err := update.Save(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("table %s", id)
		}
		return nil, fmt.Errorf("failed to update table: %w", err)
	}
	return mapToTable(updated), nil
}

func (r *tableRepository) Delete(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error {
	err := clientFromContext(ctx, r.client).DiningTable.UpdateOneID(id).
		Where(liveTableOf(restaurantID)).
		SetDeletedAt(time.Now()).
		Exec(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return apperr.NotFound("table %s", id)
		}
		return fmt.Errorf("failed to delete table: %w", err)
	}
	return nil
}

func (r *tableRepository) GetAuthorizationResource(ctx context.Context, id uuid.UUID) (authz.Resource, error) {
	rest, err := clientFromContext(ctx, r.client).DiningTable.Query().
		Where(diningtable.IDEQ(id), diningtable.DeletedAtIsNil()).
		QueryArea().
		QueryRestaurant().
		Select(restaurant.FieldID, restaurant.FieldOwnerID).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return authz.Resource{}, apperr.NotFound("table %s", id)
		}
		return authz.Resource{}, fmt.Errorf("failed to get table: %w", err)
	}

	return authz.Resource{
		RestaurantID: rest.ID,
		OwnerUserID:  rest.OwnerID,
	}, nil
}

func mapToTable(t *ent.DiningTable) *dto.Table {
	return &dto.Table{
		ID:           t.ID,
		Name:         t.Name,
		Capacity:     t.Capacity,
		DisplayOrder: t.DisplayOrder,
		IsActive:     t.IsActive,
		AreaID:       t.AreaID,
	}
}
