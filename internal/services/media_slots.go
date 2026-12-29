package services

import (
	"context"
	"fmt"
	"time"

	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent/mediaupload"
	"github.com/google/uuid"
)

type mediaSlots[Slot comparable, R any] struct {
	media     MediaService
	purposes  map[Slot]mediaupload.Purpose
	authorize func(ctx context.Context, actor authz.Actor, resourceID uuid.UUID) error
	current   func(ctx context.Context, resourceID uuid.UUID, slot Slot) (*uuid.UUID, error)
	swap      func(ctx context.Context, resourceID uuid.UUID, slot Slot, assetID *uuid.UUID) (*uuid.UUID, error)
	reload    func(ctx context.Context, resourceID uuid.UUID) (R, error)
}

func (m mediaSlots[Slot, R]) CreateUpload(ctx context.Context, actor authz.Actor, resourceID uuid.UUID, slot Slot, req *dto.CreateUploadRequest) (*dto.CreateUploadResult, error) {
	purpose, err := m.authorizeSlot(ctx, actor, resourceID, slot)
	if err != nil {
		return nil, err
	}
	return m.media.CreateUpload(ctx, actor, purpose, req, time.Now())
}

func (m mediaSlots[Slot, R]) Attach(ctx context.Context, actor authz.Actor, resourceID uuid.UUID, slot Slot, uploadID uuid.UUID) (R, error) {
	var zero R
	purpose, err := m.authorizeSlot(ctx, actor, resourceID, slot)
	if err != nil {
		return zero, err
	}
	if _, err := m.media.ConsumeUpload(ctx, actor, uploadID, purpose, m.writer(resourceID, slot)); err != nil {
		return zero, err
	}
	return m.reload(ctx, resourceID)
}

func (m mediaSlots[Slot, R]) Clear(ctx context.Context, actor authz.Actor, resourceID uuid.UUID, slot Slot) (R, error) {
	var zero R
	if _, err := m.authorizeSlot(ctx, actor, resourceID, slot); err != nil {
		return zero, err
	}
	assetID, err := m.current(ctx, resourceID, slot)
	if err != nil {
		return zero, err
	}
	if assetID != nil {
		emptySlot := func(ctx context.Context) error {
			_, err := m.swap(ctx, resourceID, slot, nil)
			return err
		}
		if err := m.media.DeleteAndDetachAsset(ctx, *assetID, emptySlot); err != nil {
			return zero, err
		}
	}
	return m.reload(ctx, resourceID)
}

func (m mediaSlots[Slot, R]) authorizeSlot(ctx context.Context, actor authz.Actor, resourceID uuid.UUID, slot Slot) (mediaupload.Purpose, error) {
	if err := m.authorize(ctx, actor, resourceID); err != nil {
		return "", err
	}
	purpose, ok := m.purposes[slot]
	if !ok {
		return "", fmt.Errorf("media slots: no purpose registered for slot %v", slot)
	}
	return purpose, nil
}

func (m mediaSlots[Slot, R]) writer(resourceID uuid.UUID, slot Slot) MediaFieldWriter {
	return func(ctx context.Context, newID uuid.UUID) (*uuid.UUID, error) {
		return m.swap(ctx, resourceID, slot, &newID)
	}
}
