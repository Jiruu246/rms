package repos

import (
	"context"
	"fmt"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/google/uuid"
)

// mediaSlotTable is the repository side of a resource's media slots: which
// column stores each slot, and how to load and update the resource's row.
// Each resource declares one (see restaurantImageSlots); swap is the shared
// read-then-write that MediaService's MediaFieldWriter needs.
type mediaSlotTable[Slot comparable, E any, M any] struct {
	// entity names the resource in errors, e.g. "restaurant".
	entity  string
	columns map[Slot]mediaSlotColumn[E, M]
	load    func(ctx context.Context, c *ent.Client, id uuid.UUID) (E, error)
	update  func(c *ent.Client, id uuid.UUID) entityUpdater[E, M]
}

// mediaSlotColumn is one slot's column as typed ent operations. set and clear
// act on the mutation rather than a specific builder, so they work with any
// update builder.
type mediaSlotColumn[E any, M any] struct {
	get   func(E) *uuid.UUID
	set   func(M, uuid.UUID)
	clear func(M)
}

// entityUpdater is the part of an ent UpdateOne builder that swap uses.
type entityUpdater[E any, M any] interface {
	Mutation() M
	Save(ctx context.Context) (E, error)
}

func (t mediaSlotTable[Slot, E, M]) current(ctx context.Context, client *ent.Client, id uuid.UUID, slot Slot) (*uuid.UUID, error) {
	col, ok := t.columns[slot]
	if !ok {
		return nil, fmt.Errorf("%s repo: no column registered for media slot %v", t.entity, slot)
	}

	row, err := t.load(ctx, clientFromContext(ctx, client), id)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("%s %s", t.entity, id)
		}
		return nil, fmt.Errorf("failed to get %s media slot: %w", t.entity, err)
	}
	return col.get(row), nil
}

func (t mediaSlotTable[Slot, E, M]) swap(ctx context.Context, client *ent.Client, id uuid.UUID, slot Slot, assetID *uuid.UUID) (*uuid.UUID, error) {
	col, ok := t.columns[slot]
	if !ok {
		return nil, fmt.Errorf("%s repo: no column registered for media slot %v", t.entity, slot)
	}

	previous, err := t.current(ctx, client, id, slot)
	if err != nil {
		return nil, err
	}

	update := t.update(clientFromContext(ctx, client), id)
	if assetID != nil {
		col.set(update.Mutation(), *assetID)
	} else {
		col.clear(update.Mutation())
	}
	if _, err := update.Save(ctx); err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("%s %s", t.entity, id)
		}
		return nil, fmt.Errorf("failed to update %s media slot: %w", t.entity, err)
	}

	return previous, nil
}
