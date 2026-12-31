package repos

import (
	"context"
	"fmt"
	"time"

	"entgo.io/ent/dialect/sql/sqlgraph"
	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/modifier"
	"github.com/Jiruu246/rms/internal/ent/modifieroption"
	"github.com/Jiruu246/rms/internal/ent/restaurant"
	"github.com/google/uuid"
)

var errSelectRange = apperr.Invalid("min_select cannot be greater than max_select")

type ModifierQueryOptions func(*ent.ModifierQuery)

func WithModifierOptions() ModifierQueryOptions {
	return func(query *ent.ModifierQuery) {
		query.WithModifierOptions(func(oq *ent.ModifierOptionQuery) {
			oq.Where(modifieroption.DeletedAtIsNil()).
				Order(ent.Asc(modifieroption.FieldPosition, modifieroption.FieldName, modifieroption.FieldID))
		})
	}
}

type ModifierRepository interface {
	Create(ctx context.Context, req *dto.CreateModifierRequest) (uuid.UUID, error)
	List(ctx context.Context, restaurantID uuid.UUID) ([]*dto.Modifier, error)
	GetByID(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) (*dto.Modifier, error)
	Update(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, req *dto.UpdateModifierRequest) error
	Delete(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error
	GetAuthorizationResource(ctx context.Context, id uuid.UUID) (authz.Resource, error)
}

type modifierRepository struct {
	client *ent.Client
}

func NewEntModifierRepository(client *ent.Client) ModifierRepository {
	return &modifierRepository{
		client: client,
	}
}

func (r *modifierRepository) Create(ctx context.Context, req *dto.CreateModifierRequest) (uuid.UUID, error) {
	created, err := clientFromContext(ctx, r.client).Modifier.Create().
		SetName(req.Name).
		SetMinSelect(req.MinSelect).
		SetNillableMaxSelect(req.MaxSelect).
		SetRestaurantID(req.RestaurantID).
		Save(ctx)
	if err != nil {
		if sqlgraph.IsCheckConstraintError(err) {
			return uuid.Nil, errSelectRange
		}
		return uuid.Nil, fmt.Errorf("failed to create modifier: %w", err)
	}
	return created.ID, nil
}

func (r *modifierRepository) GetByID(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) (*dto.Modifier, error) {
	query := clientFromContext(ctx, r.client).Modifier.Query().
		Where(modifier.IDEQ(id), modifier.RestaurantIDEQ(restaurantID), modifier.DeletedAtIsNil())
	WithModifierOptions()(query)

	m, err := query.Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("modifier %s", id)
		}
		return nil, fmt.Errorf("failed to get modifier: %w", err)
	}
	return mapToModifier(m), nil
}

func (r *modifierRepository) Update(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, req *dto.UpdateModifierRequest) error {
	update := clientFromContext(ctx, r.client).Modifier.UpdateOneID(id).
		Where(modifier.RestaurantIDEQ(restaurantID), modifier.DeletedAtIsNil())
	if req.Name != nil {
		update.SetName(*req.Name)
	}
	if req.MinSelect != nil {
		update.SetMinSelect(*req.MinSelect)
	}
	if req.MaxSelect != nil {
		update.SetMaxSelect(*req.MaxSelect)
	}
	if err := update.Exec(ctx); err != nil {
		if ent.IsNotFound(err) {
			return apperr.NotFound("modifier %s", id)
		}
		if sqlgraph.IsCheckConstraintError(err) {
			return errSelectRange
		}
		return fmt.Errorf("failed to update modifier: %w", err)
	}
	return nil
}

func (r *modifierRepository) Delete(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error {
	err := clientFromContext(ctx, r.client).Modifier.
		UpdateOneID(id).
		Where(modifier.RestaurantIDEQ(restaurantID), modifier.DeletedAtIsNil()).
		SetDeletedAt(time.Now()).
		ClearMenuItems().
		Exec(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return apperr.NotFound("modifier %s", id)
		}
		return fmt.Errorf("failed to delete modifier: %w", err)
	}
	return nil
}

func (r *modifierRepository) List(ctx context.Context, restaurantID uuid.UUID) ([]*dto.Modifier, error) {
	query := r.client.Modifier.Query().
		Where(modifier.RestaurantIDEQ(restaurantID), modifier.DeletedAtIsNil()).
		Order(ent.Asc(modifier.FieldName, modifier.FieldID))
	WithModifierOptions()(query)

	modifiers, err := query.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get modifiers: %w", err)
	}
	responses := make([]*dto.Modifier, 0, len(modifiers))
	for _, m := range modifiers {
		responses = append(responses, mapToModifier(m))
	}
	return responses, nil
}

func (r *modifierRepository) GetAuthorizationResource(ctx context.Context, id uuid.UUID) (authz.Resource, error) {
	rest, err := r.client.Modifier.
		Query().
		Where(modifier.IDEQ(id), modifier.DeletedAtIsNil()).
		QueryRestaurant().
		Select(restaurant.FieldID, restaurant.FieldOwnerID).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return authz.Resource{}, apperr.NotFound("modifier %s", id)
		}
		return authz.Resource{}, fmt.Errorf("failed to get modifier: %w", err)
	}

	return authz.Resource{
		RestaurantID: rest.ID,
		OwnerUserID:  rest.OwnerID,
	}, nil
}

func mapToModifier(m *ent.Modifier) *dto.Modifier {
	var options []dto.ModifierOption
	if m.Edges.ModifierOptions != nil {
		options = make([]dto.ModifierOption, len(m.Edges.ModifierOptions))
		for i, option := range m.Edges.ModifierOptions {
			options[i] = *mapToModifierOptionResponse(option)
		}
	}

	return &dto.Modifier{
		ID:           m.ID,
		Name:         m.Name,
		MinSelect:    m.MinSelect,
		MaxSelect:    m.MaxSelect,
		RestaurantID: m.RestaurantID,
		Options:      options,
	}
}
