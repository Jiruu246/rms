package repos

import (
	"context"
	"fmt"
	"strings"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/mediaasset"
	"github.com/google/uuid"
)

// MediaAssetRepository reads and soft-deletes finalized media assets. Assets
// are only ever created via MediaUploadRepository.Consume, which is the sole
// codepath that can produce one — this interface has no Create for that
// reason.
type MediaAssetRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*ent.MediaAsset, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type mediaAssetRepository struct {
	client *ent.Client
}

func NewEntMediaAssetRepository(client *ent.Client) MediaAssetRepository {
	return &mediaAssetRepository{client: client}
}

func (r *mediaAssetRepository) GetByID(ctx context.Context, id uuid.UUID) (*ent.MediaAsset, error) {
	c := clientFromContext(ctx, r.client)
	asset, err := c.MediaAsset.
		Query().
		Where(mediaasset.ID(id), mediaasset.StatusEQ(mediaasset.StatusActive)).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("media asset %s", id)
		}
		return nil, fmt.Errorf("failed to get media asset: %w", err)
	}

	return asset, nil
}

func (r *mediaAssetRepository) Delete(ctx context.Context, id uuid.UUID) error {
	c := clientFromContext(ctx, r.client)
	err := c.MediaAsset.
		UpdateOneID(id).
		Where(mediaasset.StatusEQ(mediaasset.StatusActive)).
		SetStatus(mediaasset.StatusDeleted).
		Exec(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return apperr.NotFound("media asset %s", id)
		}
		return fmt.Errorf("failed to delete media asset: %w", err)
	}

	return nil
}

// buildAssetURL returns the public URL of an eager-loaded asset, or "" if there
// is no asset or no public base URL is configured.
func buildAssetURL(publicBaseURL string, asset *ent.MediaAsset) string {
	if asset == nil || publicBaseURL == "" {
		return ""
	}
	return strings.TrimSuffix(publicBaseURL, "/") + "/" + asset.StorageKey
}
