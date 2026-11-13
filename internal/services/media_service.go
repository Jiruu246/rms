package services

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/mediaupload"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/Jiruu246/rms/pkg/storage"
)

const (
	stagingKeyPrefix = "uploads"
	mediaKeyPrefix   = "media"
)

// uploadConstraints is the per-purpose policy a requested upload is checked
// against. It is deliberately code, not config: the set of purposes is fixed
// and small, and each one maps to a specific place in the product (a menu
// item image, a restaurant logo, ...) that changing requires a code change
// anyway.
type uploadConstraints struct {
	AllowedContentTypes map[string]struct{}
	MaxSizeBytes        int64
}

func allowedContentTypes(types ...string) map[string]struct{} {
	set := make(map[string]struct{}, len(types))
	for _, t := range types {
		set[t] = struct{}{}
	}
	return set
}

// toDTO exposes the constraints to the client so it can validate a file
// before upload instead of guessing at limits the server enforces anyway.
func (c uploadConstraints) toDTO() dto.UploadConstraints {
	types := make([]string, 0, len(c.AllowedContentTypes))
	for t := range c.AllowedContentTypes {
		types = append(types, t)
	}
	sort.Strings(types)
	return dto.UploadConstraints{
		MaxSizeBytes:        c.MaxSizeBytes,
		AllowedContentTypes: types,
	}
}

// validate checks a requested upload's content type and size against the
// constraints. This is the only place they are enforced: the grant then binds
// both, so the storage provider refuses an upload that differs.
func (c uploadConstraints) validate(contentType string, sizeBytes int64) error {
	if sizeBytes <= 0 || sizeBytes > c.MaxSizeBytes {
		return apperr.Invalid("upload size %d is outside the allowed range of 1 to %d bytes", sizeBytes, c.MaxSizeBytes)
	}
	if _, ok := c.AllowedContentTypes[contentType]; !ok {
		return apperr.Invalid("content type %q is not allowed for this upload purpose", contentType)
	}
	return nil
}

// purposeConstraints declares what each upload purpose accepts. SVG is
// deliberately excluded even for logos: it can embed scripts and this
// content is potentially served back to other users.
var purposeConstraints = map[mediaupload.Purpose]uploadConstraints{
	mediaupload.PurposeMenuItemImage: {
		AllowedContentTypes: allowedContentTypes("image/jpeg", "image/png", "image/webp"),
		MaxSizeBytes:        10 << 20, // 10 MiB
	},
	mediaupload.PurposeRestaurantLogo: {
		AllowedContentTypes: allowedContentTypes("image/jpeg", "image/png", "image/webp"),
		MaxSizeBytes:        5 << 20, // 5 MiB
	},
	mediaupload.PurposeRestaurantCoverImage: {
		AllowedContentTypes: allowedContentTypes("image/jpeg", "image/png", "image/webp"),
		MaxSizeBytes:        10 << 20, // 10 MiB
	},
}

type MediaService interface {
	CreateUpload(ctx context.Context, actor authz.Actor, purpose mediaupload.Purpose, req *dto.CreateUploadRequest, now time.Time) (*dto.CreateUploadResult, error)
	ConsumeUpload(ctx context.Context, actor authz.Actor, uploadID uuid.UUID, expectedPurpose mediaupload.Purpose, attach AttachMediaFunc) (*dto.MediaAsset, error)
	DeleteMedia(ctx context.Context, actor authz.Actor, mediaID uuid.UUID) error
}

// AttachMediaFunc is the caller's write that references a newly created
// asset (e.g. pointing a restaurant's logo column at it). ConsumeUpload runs
// it inside the same transaction that creates the asset, so either both
// commit or neither does.
type AttachMediaFunc func(ctx context.Context, asset *dto.MediaAsset) error

// preparedUpload is an upload that has been validated and whose object has
// been copied to its final key, but that has not been written to the
// database yet.
type preparedUpload struct {
	uploadID    uuid.UUID
	finalKey    storage.ObjectKey
	contentType string
	sizeBytes   int64
}

type mediaService struct {
	uploadRepo        repos.MediaUploadRepository
	assetRepo         repos.MediaAssetRepository
	provider          storage.StorageProvider
	uploadGrantExpiry time.Duration
	transactor        repos.Transactor
}

func NewMediaService(
	transactor repos.Transactor,
	uploadRepo repos.MediaUploadRepository,
	assetRepo repos.MediaAssetRepository,
	provider storage.StorageProvider,
	uploadGrantExpiry time.Duration,
) MediaService {
	return &mediaService{
		uploadRepo:        uploadRepo,
		assetRepo:         assetRepo,
		provider:          provider,
		uploadGrantExpiry: uploadGrantExpiry,
		transactor:        transactor,
	}
}

func (s *mediaService) CreateUpload(ctx context.Context, actor authz.Actor, purpose mediaupload.Purpose, req *dto.CreateUploadRequest, createdTime time.Time) (*dto.CreateUploadResult, error) {
	constraints, err := s.resolveConstraints(purpose)
	if err != nil {
		return nil, err
	}
	if err := constraints.validate(req.ContentType, req.SizeBytes); err != nil {
		return nil, err
	}

	key := storage.ObjectKey(fmt.Sprintf("%s/%s", stagingKeyPrefix, uuid.New()))
	createdTime = createdTime.UTC()
	finalKey := storage.ObjectKey(fmt.Sprintf("%s/%04d/%02d/%s", mediaKeyPrefix, createdTime.Year(), createdTime.Month(), uuid.New()))

	grantReq := storage.UploadRequest{
		Key:         key,
		Expiry:      s.uploadGrantExpiry,
		ContentType: req.ContentType,
		SizeBytes:   req.SizeBytes,
	}
	grant, err := s.provider.CreateUploadGrant(ctx, grantReq)
	if err != nil {
		return nil, err
	}

	upload, err := s.uploadRepo.Create(ctx, repos.CreateMediaUploadParams{
		OwnerID:   actor.UserID,
		Purpose:   purpose,
		ObjectKey: string(key),
		FinalKey:  string(finalKey),
		ExpiresAt: grant.ExpiresAt,
	})
	if err != nil {
		return nil, err
	}

	return &dto.CreateUploadResult{
		UploadID:    upload.ID,
		ExpiresAt:   grant.ExpiresAt,
		Upload:      dto.NewUploadGrant(grant),
		Constraints: constraints.toDTO(),
	}, nil
}

func (s *mediaService) resolveConstraints(purpose mediaupload.Purpose) (uploadConstraints, error) {
	if err := mediaupload.PurposeValidator(purpose); err != nil {
		return uploadConstraints{}, apperr.Invalid("unknown upload purpose %q", purpose)
	}
	// purposeConstraints is total over every value PurposeValidator accepts,
	// so a lookup miss here would mean the two fell out of sync.
	constraints, ok := purposeConstraints[purpose]
	if !ok {
		return uploadConstraints{}, fmt.Errorf("media service: no upload constraints registered for purpose %q", purpose)
	}
	return constraints, nil
}

// ConsumeUpload turns a completed upload into a MediaAsset and hands it to
// attach, all in one transaction. Storage calls happen before that
// transaction opens, so ConsumeUpload must not itself be called inside one.
// attach may be nil when the caller has nothing to write alongside the asset.
func (s *mediaService) ConsumeUpload(ctx context.Context, actor authz.Actor, uploadID uuid.UUID, expectedPurpose mediaupload.Purpose, attach AttachMediaFunc) (*dto.MediaAsset, error) {
	prepared, err := s.prepareUpload(ctx, actor, uploadID, expectedPurpose)
	if err != nil {
		return nil, err
	}

	asset, err := repos.WithinTxResult(ctx, s.transactor, func(ctx context.Context) (*dto.MediaAsset, error) {
		created, err := s.uploadRepo.Consume(ctx, actor.UserID, prepared.uploadID, repos.ConsumeMediaUploadParams{
			StorageKey:  string(prepared.finalKey),
			ContentType: prepared.contentType,
			SizeBytes:   prepared.sizeBytes,
		})
		if err != nil {
			return nil, err
		}

		asset := dto.NewMediaAsset(created)
		if attach != nil {
			if err := attach(ctx, asset); err != nil {
				return nil, err
			}
		}
		return asset, nil
	})
	if err != nil {
		// The copy is deliberately not deleted here. The rollback restored the
		// upload row, which records the copy's key: a retry overwrites that same
		// object, and if the upload is never retried, the expired-upload sweep
		// deletes it. Deleting here instead would race a concurrent consume of
		// the same upload that committed while this one failed.
		return nil, err
	}

	return asset, nil
}

// prepareUpload does the storage-provider half of consuming an upload: it
// checks the staged object exists and copies it to its final key.
func (s *mediaService) prepareUpload(ctx context.Context, actor authz.Actor, uploadID uuid.UUID, expectedPurpose mediaupload.Purpose) (*preparedUpload, error) {
	upload, err := s.uploadRepo.GetByID(ctx, actor.UserID, uploadID)
	if err != nil {
		return nil, err
	}

	if err := s.validateConsumedUpload(upload, expectedPurpose); err != nil {
		return nil, err
	}

	stagedObj, err := s.provider.StatObject(ctx, storage.ObjectKey(upload.ObjectKey))
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return nil, apperr.Conflict("no object has been uploaded for media upload %s", uploadID)
		}
		return nil, err
	}
	if stagedObj.Key != storage.ObjectKey(upload.ObjectKey) {
		return nil, fmt.Errorf("media service: storage provider returned object for key %q, expected %q", stagedObj.Key, upload.ObjectKey)
	}

	finalKey := storage.ObjectKey(upload.FinalKey)
	if err := s.finalizeObject(ctx, uploadID, stagedObj.Key, finalKey); err != nil {
		return nil, err
	}

	return &preparedUpload{
		uploadID:    uploadID,
		finalKey:    finalKey,
		contentType: stagedObj.Metadata.ContentType,
		sizeBytes:   stagedObj.Metadata.SizeBytes,
	}, nil
}

// finalizeObject copies the staging object to the upload's final key.
func (s *mediaService) finalizeObject(ctx context.Context, uploadID uuid.UUID, staged, finalKey storage.ObjectKey) error {
	if err := s.provider.CopyObject(ctx, staged, finalKey); err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return apperr.Conflict("no object has been uploaded for media upload %s", uploadID)
		}
		return err
	}
	return nil
}

func (s *mediaService) validateConsumedUpload(upload *ent.MediaUpload, expectedPurpose mediaupload.Purpose) error {
	if !upload.ExpiresAt.After(time.Now()) {
		return apperr.Conflict("media upload %s has expired", upload.ID)
	}

	if expectedPurpose != "" && upload.Purpose != expectedPurpose {
		return apperr.Invalid("media upload %s was created for purpose %q, not %q", upload.ID, upload.Purpose, expectedPurpose)
	}

	return nil
}

func (s *mediaService) DeleteMedia(ctx context.Context, _ authz.Actor, mediaID uuid.UUID) error {
	return s.assetRepo.Delete(ctx, mediaID)
}
