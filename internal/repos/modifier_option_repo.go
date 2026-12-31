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

type ModifierOptionRepository interface {
	GetByIDsStrict(ctx context.Context, ids ds.Set[uuid.UUID]) (map[uuid.UUID]*dto.ModifierOption, error)
	ReplaceByModifier(ctx context.Context, restaurantID uuid.UUID, modifierID uuid.UUID, options []dto.ModifierOptionInput) error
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

// ReplaceByModifier makes options the modifier's full list: it updates the ones
// with an ID, creates the ones without, and soft-deletes the rest. IDs are kept
// because orders reference them. Call it in a transaction.
//
// It relies on callers knowing every option, so reading a modifier must always
// return all of them, never a page.
func (r *modifierOptionRepository) ReplaceByModifier(ctx context.Context, restaurantID uuid.UUID, modifierID uuid.UUID, options []dto.ModifierOptionInput) error {
	client := clientFromContext(ctx, r.client).ModifierOption

	keep := ds.NewSet[uuid.UUID]()
	for _, option := range options {
		if option.ID == nil {
			continue
		}
		if keep.Contains(*option.ID) {
			return apperr.Invalid("modifier option %s is listed twice", *option.ID)
		}
		keep.Add(*option.ID)
	}
	err := client.Update().
		Where(liveOptionOf(restaurantID, modifierID), modifieroption.IDNotIn(keep.Items()...)).
		SetDeletedAt(time.Now()).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to delete modifier options: %w", err)
	}

	var creates []*ent.ModifierOptionCreate
	for _, option := range options {
		available, maxQuantity := modifieroption.DefaultAvailable, modifieroption.DefaultMaxQuantity
		if option.Available != nil {
			available = *option.Available
		}
		if option.MaxQuantity != nil {
			maxQuantity = *option.MaxQuantity
		}

		if option.ID == nil {
			creates = append(creates, client.Create().
				SetName(option.Name).
				SetPrice(option.Price).
				SetAvailable(available).
				SetPreSelect(option.PreSelect).
				SetMaxQuantity(maxQuantity).
				SetModifierID(modifierID))
			continue
		}
		err := client.UpdateOneID(*option.ID).
			Where(liveOptionOf(restaurantID, modifierID)).
			SetName(option.Name).
			SetPrice(option.Price).
			SetAvailable(available).
			SetPreSelect(option.PreSelect).
			SetMaxQuantity(maxQuantity).
			Exec(ctx)
		if err != nil {
			if ent.IsNotFound(err) {
				return apperr.Invalid("modifier has no option %s", *option.ID)
			}
			return fmt.Errorf("failed to update modifier option: %w", err)
		}
	}
	if err := client.CreateBulk(creates...).Exec(ctx); err != nil {
		return fmt.Errorf("failed to create modifier options: %w", err)
	}
	return nil
}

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
		Available:   m.Available,
		PreSelect:   m.PreSelect,
		MaxQuantity: m.MaxQuantity,
		ModifierID:  m.ModifierID,
	}
}
