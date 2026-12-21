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
//
// E is the ent entity (e.g. *ent.Restaurant) and M its mutation
// (e.g. *ent.RestaurantMutation). ent generates distinct types per entity,
// so the table is built from small typed functions rather than one generic
// query, the same approach as pagination.SortFieldSpec.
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

// swap sets one slot to assetID (nil clears it) and returns the asset the
// slot held before, or nil if it was empty. It is meant to run inside
// MediaService's transaction, so the read and the write apply together.
//
// Known issue, accepted: the row isn't locked between the read and the write,
// so two concurrent swaps of the same slot can both report the same previous
// asset. The asset written by the swap that commits first is then left
// unreferenced but still active. Media is rarely changed, and only by the
// resource's owner, so this isn't guarded against.
func (t mediaSlotTable[Slot, E, M]) swap(ctx context.Context, client *ent.Client, id uuid.UUID, slot Slot, assetID *uuid.UUID) (*uuid.UUID, error) {
	col, ok := t.columns[slot]
	if !ok {
		return nil, fmt.Errorf("%s repo: no column registered for media slot %v", t.entity, slot)
	}

	c := clientFromContext(ctx, client)
	row, err := t.load(ctx, c, id)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("%s %s", t.entity, id)
		}
		return nil, fmt.Errorf("failed to get %s media slot: %w", t.entity, err)
	}
	previous := col.get(row)

	update := t.update(c, id)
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
