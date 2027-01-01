package repos

import (
	"context"
	"fmt"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/area"
	"github.com/Jiruu246/rms/internal/ent/diningtable"
	"github.com/Jiruu246/rms/internal/ent/restaurant"
	"github.com/google/uuid"
)

type AreaRepository interface {
	Create(ctx context.Context, req *dto.CreateAreaRequest) (*dto.Area, error)
	List(ctx context.Context, restaurantID uuid.UUID) ([]*dto.Area, error)
	GetByID(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) (*dto.Area, error)
	Update(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, req *dto.UpdateAreaRequest) (*dto.Area, error)
	Delete(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error
	HasTables(ctx context.Context, id uuid.UUID) (bool, error)
	LockForNewTable(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error
	GetAuthorizationResource(ctx context.Context, id uuid.UUID) (authz.Resource, error)
}

type areaRepository struct {
	client *ent.Client
}

func NewEntAreaRepository(client *ent.Client) AreaRepository {
	return &areaRepository{client: client}
}

func (r *areaRepository) Create(ctx context.Context, req *dto.CreateAreaRequest) (*dto.Area, error) {
	created, err := clientFromContext(ctx, r.client).Area.Create().
		SetName(req.Name).
		SetDisplayOrder(req.DisplayOrder).
		SetNillableIsActive(req.IsActive).
		SetRestaurantID(req.RestaurantID).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create area: %w", err)
	}
	return mapToArea(created), nil
}

func (r *areaRepository) List(ctx context.Context, restaurantID uuid.UUID) ([]*dto.Area, error) {
	areas, err := clientFromContext(ctx, r.client).Area.Query().
		Where(area.RestaurantIDEQ(restaurantID), area.DeletedAtIsNil()).
		Order(ent.Asc(area.FieldDisplayOrder, area.FieldName, area.FieldID)).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get areas: %w", err)
	}
	responses := make([]*dto.Area, 0, len(areas))
	for _, a := range areas {
		responses = append(responses, mapToArea(a))
	}
	return responses, nil
}

func (r *areaRepository) GetByID(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) (*dto.Area, error) {
	a, err := clientFromContext(ctx, r.client).Area.Query().
		Where(area.IDEQ(id), area.RestaurantIDEQ(restaurantID), area.DeletedAtIsNil()).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("area %s", id)
		}
		return nil, fmt.Errorf("failed to get area: %w", err)
	}
	return mapToArea(a), nil
}

func (r *areaRepository) Update(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, req *dto.UpdateAreaRequest) (*dto.Area, error) {
	updated, err := clientFromContext(ctx, r.client).Area.UpdateOneID(id).
		Where(area.RestaurantIDEQ(restaurantID), area.DeletedAtIsNil()).
		SetNillableName(req.Name).
		SetNillableDisplayOrder(req.DisplayOrder).
		SetNillableIsActive(req.IsActive).
		Save(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("area %s", id)
		}
		return nil, fmt.Errorf("failed to update area: %w", err)
	}
	return mapToArea(updated), nil
}

func (r *areaRepository) Delete(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error {
	err := clientFromContext(ctx, r.client).Area.UpdateOneID(id).
		Where(area.RestaurantIDEQ(restaurantID), area.DeletedAtIsNil()).
		SetDeletedAt(time.Now()).
		Exec(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return apperr.NotFound("area %s", id)
		}
		return fmt.Errorf("failed to delete area: %w", err)
	}
	return nil
}

func (r *areaRepository) HasTables(ctx context.Context, id uuid.UUID) (bool, error) {
	exists, err := clientFromContext(ctx, r.client).DiningTable.Query().
		Where(diningtable.AreaIDEQ(id), diningtable.DeletedAtIsNil()).
		Exist(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to check area tables: %w", err)
	}
	return exists, nil
}

// LockForNewTable checks the area exists and stops it from being deleted until
// the transaction ends. Call it inside Transactor.WithinTx, or the lock is
// released straight away.
func (r *areaRepository) LockForNewTable(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error {
	_, err := clientFromContext(ctx, r.client).Area.Query().
		Where(
			area.IDEQ(id),
			area.RestaurantIDEQ(restaurantID),
			area.DeletedAtIsNil(),
			func(s *sql.Selector) { s.ForShare() },
		).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return apperr.NotFound("area %s", id)
		}
		return fmt.Errorf("failed to lock area: %w", err)
	}
	return nil
}

func (r *areaRepository) GetAuthorizationResource(ctx context.Context, id uuid.UUID) (authz.Resource, error) {
	rest, err := clientFromContext(ctx, r.client).Area.Query().
		Where(area.IDEQ(id), area.DeletedAtIsNil()).
		QueryRestaurant().
		Select(restaurant.FieldID, restaurant.FieldOwnerID).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return authz.Resource{}, apperr.NotFound("area %s", id)
		}
		return authz.Resource{}, fmt.Errorf("failed to get area: %w", err)
	}

	return authz.Resource{
		RestaurantID: rest.ID,
		OwnerUserID:  rest.OwnerID,
	}, nil
}

func mapToArea(a *ent.Area) *dto.Area {
	return &dto.Area{
		ID:           a.ID,
		Name:         a.Name,
		DisplayOrder: a.DisplayOrder,
		IsActive:     a.IsActive,
		RestaurantID: a.RestaurantID,
	}
}
