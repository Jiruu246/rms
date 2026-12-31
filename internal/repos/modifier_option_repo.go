package repos

import (
	"context"
	"fmt"
	"maps"
	"slices"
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
// with an ID, creates the ones without, and soft-deletes the rest. The order of
// options is saved as their position. Options that didn't change are not written.
// IDs are kept because orders reference them. Call it in a transaction.
//
// It relies on callers knowing every option, so reading a modifier must always
// return all of them, never a page.
func (r *modifierOptionRepository) ReplaceByModifier(ctx context.Context, restaurantID uuid.UUID, modifierID uuid.UUID, options []dto.ModifierOptionInput) error {
	client := clientFromContext(ctx, r.client).ModifierOption

	stored, err := client.Query().Where(liveOptionOf(restaurantID, modifierID)).All(ctx)
	if err != nil {
		return fmt.Errorf("failed to get modifier options: %w", err)
	}
	// Options are taken out as they are matched, which leaves the ones to delete.
	unmatched := make(map[uuid.UUID]*ent.ModifierOption, len(stored))
	for _, option := range stored {
		unmatched[option.ID] = option
	}

	var creates []*ent.ModifierOptionCreate
	for position, option := range options {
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
				SetPosition(position).
				SetModifierID(modifierID))
			continue
		}

		current, ok := unmatched[*option.ID]
		if !ok {
			return apperr.Invalid("modifier option %s is listed twice or doesn't belong to this modifier", *option.ID)
		}
		delete(unmatched, current.ID)

		if current.Name == option.Name &&
			current.Price == option.Price &&
			current.Available == available &&
			current.PreSelect == option.PreSelect &&
			current.MaxQuantity == maxQuantity &&
			current.Position == position {
			continue
		}
		err := client.UpdateOne(current).
			SetName(option.Name).
			SetPrice(option.Price).
			SetAvailable(available).
			SetPreSelect(option.PreSelect).
			SetMaxQuantity(maxQuantity).
			SetPosition(position).
			Exec(ctx)
		if err != nil {
			return fmt.Errorf("failed to update modifier option: %w", err)
		}
	}

	if len(unmatched) > 0 {
		err := client.Update().
			Where(modifieroption.IDIn(slices.Collect(maps.Keys(unmatched))...)).
			SetDeletedAt(time.Now()).
			Exec(ctx)
		if err != nil {
			return fmt.Errorf("failed to delete modifier options: %w", err)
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
