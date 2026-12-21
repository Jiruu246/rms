package repos

import (
	"context"
	"fmt"
	"time"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/mediaupload"
	"github.com/google/uuid"
)

type MediaUploadRepository interface {
	Create(ctx context.Context, params CreateMediaUploadParams) (*ent.MediaUpload, error)
	GetByID(ctx context.Context, ownerID, id uuid.UUID) (*ent.MediaUpload, error)
	Consume(ctx context.Context, ownerID, id uuid.UUID, params ConsumeMediaUploadParams) (*ent.MediaAsset, error)
}

type CreateMediaUploadParams struct {
	OwnerID   uuid.UUID
	Purpose   mediaupload.Purpose
	ObjectKey string
	FinalKey  string
	ExpiresAt time.Time
}

type ConsumeMediaUploadParams struct {
	StorageKey  string
	ContentType string
	SizeBytes   int64
}

type mediaUploadRepository struct {
	client *ent.Client
}

func NewEntMediaUploadRepository(client *ent.Client) MediaUploadRepository {
	return &mediaUploadRepository{client: client}
}

func (r *mediaUploadRepository) Create(ctx context.Context, params CreateMediaUploadParams) (*ent.MediaUpload, error) {
	created, err := r.client.MediaUpload.
		Create().
		SetOwnerID(params.OwnerID).
		SetPurpose(params.Purpose).
		SetObjectKey(params.ObjectKey).
		SetFinalKey(params.FinalKey).
		SetExpiresAt(params.ExpiresAt).
		Save(ctx)
	if err != nil {
		if ent.IsConstraintError(err) {
			return nil, apperr.Conflict("object key %q is already in use", params.ObjectKey)
		}
		return nil, fmt.Errorf("failed to create media upload: %w", err)
	}

	return created, nil
}

func (r *mediaUploadRepository) GetByID(ctx context.Context, ownerID, id uuid.UUID) (*ent.MediaUpload, error) {
	upload, err := r.client.MediaUpload.
		Query().
		Where(mediaupload.ID(id), mediaupload.OwnerIDEQ(ownerID)).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("media upload %s", id)
		}
		return nil, fmt.Errorf("failed to get media upload: %w", err)
	}

	return upload, nil
}

func (r *mediaUploadRepository) Consume(ctx context.Context, ownerID, id uuid.UUID, params ConsumeMediaUploadParams) (*ent.MediaAsset, error) {
	c := clientFromContext(ctx, r.client)

	deleted, err := c.MediaUpload.
		Delete().
		// This is strictly limited to the owner of the upload request
		Where(mediaupload.ID(id), mediaupload.OwnerIDEQ(ownerID), mediaupload.ExpiresAtGT(time.Now())).
		Exec(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to consume media upload: %w", err)
	}
	if deleted == 0 {
		return nil, apperr.NotFound("media upload %s does not exist or has expired", id)
	}

	created, err := c.MediaAsset.
		Create().
		SetUploadedByUserID(ownerID).
		SetStorageKey(params.StorageKey).
		SetContentType(params.ContentType).
		SetSizeBytes(params.SizeBytes).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create media asset: %w", err)
	}

	return created, nil
}
