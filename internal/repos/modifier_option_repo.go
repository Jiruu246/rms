package repos

import (
	"context"
	"fmt"
	"time"

	"github.com/Jiruu246/rms/internal/apperr"
	ds "github.com/Jiruu246/rms/internal/data_structures"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/modifier"
	"github.com/Jiruu246/rms/internal/ent/modifieroption"
	"github.com/Jiruu246/rms/internal/ent/predicate"
	"github.com/google/uuid"
)

// ModifierOptionRepository soft-deletes options, because past orders reference
// them. Every method treats a deleted option, or an option of a deleted
// modifier, as if it didn't exist.
type ModifierOptionRepository interface {
	Create(ctx context.Context, modifierID uuid.UUID, req *dto.CreateModifierOptionRequest) (*dto.ModifierOption, error)
	GetByIDsStrict(ctx context.Context, ids ds.Set[uuid.UUID]) (map[uuid.UUID]*dto.ModifierOption, error)
	Update(ctx context.Context, restaurantID uuid.UUID, modifierID uuid.UUID, id uuid.UUID, req *dto.UpdateModifierOptionRequest) (*dto.ModifierOption, error)
	Delete(ctx context.Context, restaurantID uuid.UUID, modifierID uuid.UUID, id uuid.UUID) error
	DeleteByModifier(ctx context.Context, restaurantID uuid.UUID, modifierID uuid.UUID) error
}

type modifierOptionRepository struct {
	client *ent.Client
}

func NewEntModifierOptionRepository(client *ent.Client) ModifierOptionRepository {
	return &modifierOptionRepository{
		client: client,
	}
}

// liveOptionOf matches a modifier's options, if the modifier belongs to the restaurant.
func liveOptionOf(restaurantID uuid.UUID, modifierID uuid.UUID) predicate.ModifierOption {
	return modifieroption.And(
		modifieroption.ModifierIDEQ(modifierID),
		modifieroption.DeletedAtIsNil(),
		modifieroption.HasModifierWith(modifier.RestaurantIDEQ(restaurantID), modifier.DeletedAtIsNil()),
	)
}

func (r *modifierOptionRepository) Create(ctx context.Context, modifierID uuid.UUID, req *dto.CreateModifierOptionRequest) (*dto.ModifierOption, error) {
	create := clientFromContext(ctx, r.client).ModifierOption.Create().
		SetName(req.Name).
		SetPrice(req.Price).
		SetImageURL(req.ImageURL).
		SetNillableAvailable(req.Available).
		SetPreSelect(req.PreSelect).
		SetNillableMaxQuantity(req.MaxQuantity).
		SetModifierID(modifierID)
	m, err := create.Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create modifier option: %w", err)
	}
	return mapToModifierOptionResponse(m), nil
}

func (r *modifierOptionRepository) GetByIDsStrict(ctx context.Context, ids ds.Set[uuid.UUID]) (map[uuid.UUID]*dto.ModifierOption, error) {
	modifierOptions, err := r.client.ModifierOption.Query().
		Where(
			modifieroption.IDIn(ids.Items()...),
			modifieroption.DeletedAtIsNil(),
			modifieroption.HasModifierWith(modifier.DeletedAtIsNil()),
		).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get modifier options: %w", err)
	}
	if len(modifierOptions) != ids.Size() {
		return nil, apperr.NotFound("one or more modifier options")
	}
	responses := make(map[uuid.UUID]*dto.ModifierOption, len(modifierOptions))
	for _, m := range modifierOptions {
		responses[m.ID] = mapToModifierOptionResponse(m)
	}
	return responses, nil
}

func (r *modifierOptionRepository) Update(ctx context.Context, restaurantID uuid.UUID, modifierID uuid.UUID, id uuid.UUID, req *dto.UpdateModifierOptionRequest) (*dto.ModifierOption, error) {
	update := r.client.ModifierOption.UpdateOneID(id).
		Where(liveOptionOf(restaurantID, modifierID))
	if req.Name != nil {
		update.SetName(*req.Name)
	}
	if req.Price != nil {
		update.SetPrice(*req.Price)
	}
	if req.ImageURL != nil {
		update.SetImageURL(*req.ImageURL)
	}
	if req.Available != nil {
		update.SetAvailable(*req.Available)
	}
	if req.PreSelect != nil {
		update.SetPreSelect(*req.PreSelect)
	}
	if req.MaxQuantity != nil {
		update.SetMaxQuantity(*req.MaxQuantity)
	}
	m, err := update.Save(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("modifier option %s", id)
		}
		return nil, fmt.Errorf("failed to update modifier option: %w", err)
	}
	return mapToModifierOptionResponse(m), nil
}

func (r *modifierOptionRepository) Delete(ctx context.Context, restaurantID uuid.UUID, modifierID uuid.UUID, id uuid.UUID) error {
	err := r.client.ModifierOption.
		UpdateOneID(id).
		Where(liveOptionOf(restaurantID, modifierID)).
		SetDeletedAt(time.Now()).
		Exec(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return apperr.NotFound("modifier option %s", id)
		}
		return fmt.Errorf("failed to delete modifier option: %w", err)
	}
	return nil
}

// DeleteByModifier soft-deletes all of a modifier's options. Call it before
// deleting the modifier itself, which hides its options from this repo.
func (r *modifierOptionRepository) DeleteByModifier(ctx context.Context, restaurantID uuid.UUID, modifierID uuid.UUID) error {
	err := clientFromContext(ctx, r.client).ModifierOption.
		Update().
		Where(liveOptionOf(restaurantID, modifierID)).
		SetDeletedAt(time.Now()).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to delete modifier options: %w", err)
	}
	return nil
}

func mapToModifierOptionResponse(m *ent.ModifierOption) *dto.ModifierOption {
	return &dto.ModifierOption{
		ID:          m.ID,
		Name:        m.Name,
		Price:       m.Price,
		ImageURL:    m.ImageURL,
		Available:   m.Available,
		PreSelect:   m.PreSelect,
		MaxQuantity: m.MaxQuantity,
		ModifierID:  m.ModifierID,
	}
}
