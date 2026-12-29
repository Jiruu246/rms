package services

import (
	"context"
	"errors"
	"fmt"
	"log"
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

func (c uploadConstraints) validate(contentType string, sizeBytes int64) error {
	if sizeBytes <= 0 || sizeBytes > c.MaxSizeBytes {
		return apperr.Invalid("upload size %d is outside the allowed range of 1 to %d bytes", sizeBytes, c.MaxSizeBytes)
	}
	if _, ok := c.AllowedContentTypes[contentType]; !ok {
		return apperr.Invalid("content type %q is not allowed for this upload purpose", contentType)
	}
	return nil
}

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
	ConsumeUpload(ctx context.Context, actor authz.Actor, uploadID uuid.UUID, expectedPurpose mediaupload.Purpose, write MediaFieldWriter) (uuid.UUID, error)
	DeleteAndDetachAsset(ctx context.Context, assetID uuid.UUID, detach func(ctx context.Context) error) error
}

type MediaFieldWriter func(ctx context.Context, newID uuid.UUID) (displaced *uuid.UUID, err error)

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

	constraints, ok := purposeConstraints[purpose]
	if !ok {
		return uploadConstraints{}, fmt.Errorf("media service: no upload constraints registered for purpose %q", purpose)
	}
	return constraints, nil
}

func (s *mediaService) ConsumeUpload(ctx context.Context, actor authz.Actor, uploadID uuid.UUID, expectedPurpose mediaupload.Purpose, write MediaFieldWriter) (uuid.UUID, error) {
	prepared, err := s.prepareUpload(ctx, actor, uploadID, expectedPurpose)
	if err != nil {
		return uuid.Nil, err
	}

	type result struct {
		assetID    uuid.UUID
		retiredKey storage.ObjectKey
	}
	res, err := repos.WithinTxResult(ctx, s.transactor, func(ctx context.Context) (result, error) {
		newAsset, err := s.uploadRepo.Consume(ctx, actor.UserID, prepared.uploadID, repos.ConsumeMediaUploadParams{
			StorageKey:  string(prepared.finalKey),
			ContentType: prepared.contentType,
			SizeBytes:   prepared.sizeBytes,
		})
		if err != nil {
			return result{}, err
		}

		displaced, err := write(ctx, newAsset.ID)
		if err != nil {
			return result{}, err
		}
		retiredKey, err := s.deleteFromDatabase(ctx, displaced)
		if err != nil {
			return result{}, err
		}
		return result{assetID: newAsset.ID, retiredKey: retiredKey}, nil
	})
	if err != nil {
		// The object copied to final_key above is now referenced by no asset,
		// but it is deliberately left in place:
		//
		//  - It may not be ours alone. Every consume of this upload copies to
		//    the same final_key, so if a concurrent consume (e.g. a double
		//    click) committed while this one failed, that object backs its
		//    live asset. Deleting it would break an image that saved fine.
		//  - A retry reuses it. The rollback restored the upload row, which
		//    still holds final_key, so a retry overwrites the same object
		//    instead of leaving a second one.
		//  - It isn't lost. If the upload is never retried, its row expires
		//    and still records final_key, so the expired-upload sweep can
		//    delete the object (to be built).
		return uuid.Nil, err
	}

	// The new image is already live, so failing to delete the old file must not
	// fail the request.
	if res.retiredKey != "" {
		if err := s.deleteFromMediaStorage(context.WithoutCancel(ctx), res.retiredKey); err != nil {
			log.Printf("%v; leaving it orphaned", err)
		}
	}
	return res.assetID, nil
}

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

func (s *mediaService) deleteFromDatabase(ctx context.Context, retiredId *uuid.UUID) (storage.ObjectKey, error) {
	if retiredId == nil {
		return "", nil
	}

	retiredAsset, err := s.assetRepo.GetByID(ctx, *retiredId)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return "", nil
		}
		return "", err
	}
	if err := s.assetRepo.Delete(ctx, retiredAsset.ID); err != nil {
		return "", err
	}
	return storage.ObjectKey(retiredAsset.StorageKey), nil
}

func (s *mediaService) deleteFromMediaStorage(ctx context.Context, key storage.ObjectKey) error {
	if err := s.provider.DeleteObject(ctx, key); err != nil {
		return fmt.Errorf("media service: failed to delete object %q: %v", key, err)
	}
	return nil
}

func (s *mediaService) DeleteAndDetachAsset(ctx context.Context, assetID uuid.UUID, detach func(ctx context.Context) error) error {
	// A client disconnecting must not stop the writes once the file is gone.
	ctx = context.WithoutCancel(ctx)

	asset, err := s.assetRepo.GetByID(ctx, assetID)
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		return err
	}
	if err == nil {
		if err := s.deleteFromMediaStorage(ctx, storage.ObjectKey(asset.StorageKey)); err != nil {
			return err
		}
	}

	return s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.assetRepo.Delete(ctx, assetID); err != nil && !errors.Is(err, apperr.ErrNotFound) {
			return err
		}
		return detach(ctx)
	})
}
