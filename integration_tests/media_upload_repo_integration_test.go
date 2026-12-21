package integration_tests

import (
	"testing"
	"time"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/ent/mediaupload"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

// MediaUploadRepositoryTestSuite exercises MediaUploadRepository directly
// against a real Postgres instance — there is no HTTP handler for media
// uploads yet (this stage only adds persistence), so unlike the other
// integration suites this one calls the repository, not the server.
type MediaUploadRepositoryTestSuite struct {
	IntegrationTestSuite
}

func TestMediaUploadRepositoryTestSuite(t *testing.T) {
	suite.Run(t, new(MediaUploadRepositoryTestSuite))
}

func (s *MediaUploadRepositoryTestSuite) TestCreateAndGetByID() {
	user, err := SetupUser(s.client, s.T().Context())
	s.Require().NoError(err)

	repo := repos.NewEntMediaUploadRepository(s.client)

	created, err := repo.Create(s.T().Context(), repos.CreateMediaUploadParams{
		OwnerID:   user.ID,
		Purpose:   mediaupload.PurposeMenuItemImage,
		ObjectKey: "uploads/" + uuid.NewString(),
		FinalKey:  "media/" + uuid.NewString(),
		ExpiresAt: time.Now().Add(time.Hour),
	})
	s.Require().NoError(err)

	fetched, err := repo.GetByID(s.T().Context(), user.ID, created.ID)
	s.Require().NoError(err)
	s.Equal(created.ID, fetched.ID)
	s.Equal(created.ObjectKey, fetched.ObjectKey)
}

func (s *MediaUploadRepositoryTestSuite) TestCreate_DuplicateObjectKey_Conflict() {
	user, err := SetupUser(s.client, s.T().Context())
	s.Require().NoError(err)

	repo := repos.NewEntMediaUploadRepository(s.client)
	key := "uploads/" + uuid.NewString()

	_, err = repo.Create(s.T().Context(), repos.CreateMediaUploadParams{
		OwnerID:   user.ID,
		Purpose:   mediaupload.PurposeMenuItemImage,
		ObjectKey: key,
		FinalKey:  "media/" + uuid.NewString(),
		ExpiresAt: time.Now().Add(time.Hour),
	})
	s.Require().NoError(err)

	_, err = repo.Create(s.T().Context(), repos.CreateMediaUploadParams{
		OwnerID:   user.ID,
		Purpose:   mediaupload.PurposeMenuItemImage,
		ObjectKey: key,
		FinalKey:  "media/" + uuid.NewString(),
		ExpiresAt: time.Now().Add(time.Hour),
	})
	s.Require().Error(err)
	s.ErrorIs(err, apperr.ErrConflict)
}

func (s *MediaUploadRepositoryTestSuite) TestGetByID_WrongOwner_NotFound() {
	upload, err := SetupMediaUpload(s.client, s.T().Context())
	s.Require().NoError(err)

	otherUser, err := SetupUser(s.client, s.T().Context())
	s.Require().NoError(err)

	repo := repos.NewEntMediaUploadRepository(s.client)
	_, err = repo.GetByID(s.T().Context(), otherUser.ID, upload.ID)
	s.Require().Error(err)
	s.ErrorIs(err, apperr.ErrNotFound)
}

func (s *MediaUploadRepositoryTestSuite) TestConsume_Success() {
	upload, err := SetupMediaUpload(s.client, s.T().Context())
	s.Require().NoError(err)

	finalKey := "media/" + uuid.NewString()
	repo := repos.NewEntMediaUploadRepository(s.client)
	asset, err := repo.Consume(s.T().Context(), upload.OwnerID, upload.ID, repos.ConsumeMediaUploadParams{
		StorageKey:  finalKey,
		ContentType: "image/png",
		SizeBytes:   4096,
	})
	s.Require().NoError(err)
	s.Equal(finalKey, asset.StorageKey)
	s.NotEqual(upload.ObjectKey, asset.StorageKey)
	s.Equal(upload.OwnerID, asset.UploadedByUserID)
	s.Equal(int64(4096), asset.SizeBytes)

	// Consuming deletes the upload row, which is what makes it single-use.
	exists, err := s.client.MediaUpload.Query().Where(mediaupload.ID(upload.ID)).Exist(s.T().Context())
	s.Require().NoError(err)
	s.False(exists)
}

func (s *MediaUploadRepositoryTestSuite) TestConsume_Twice_NotFound() {
	upload, err := SetupMediaUpload(s.client, s.T().Context())
	s.Require().NoError(err)

	repo := repos.NewEntMediaUploadRepository(s.client)
	params := repos.ConsumeMediaUploadParams{StorageKey: "media/" + uuid.NewString(), ContentType: "image/png", SizeBytes: 1024}

	_, err = repo.Consume(s.T().Context(), upload.OwnerID, upload.ID, params)
	s.Require().NoError(err)

	_, err = repo.Consume(s.T().Context(), upload.OwnerID, upload.ID, params)
	s.Require().Error(err)
	s.ErrorIs(err, apperr.ErrNotFound)
}

func (s *MediaUploadRepositoryTestSuite) TestConsume_WrongOwner_NotFound() {
	upload, err := SetupMediaUpload(s.client, s.T().Context())
	s.Require().NoError(err)

	otherUser, err := SetupUser(s.client, s.T().Context())
	s.Require().NoError(err)

	repo := repos.NewEntMediaUploadRepository(s.client)
	_, err = repo.Consume(s.T().Context(), otherUser.ID, upload.ID, repos.ConsumeMediaUploadParams{
		StorageKey:  "media/" + uuid.NewString(),
		ContentType: "image/png",
		SizeBytes:   1024,
	})
	s.Require().Error(err)
	s.ErrorIs(err, apperr.ErrNotFound)

	// The upload must still be pending — a failed consume attempt by a
	// non-owner must not delete it.
	exists, err := s.client.MediaUpload.Query().Where(mediaupload.ID(upload.ID)).Exist(s.T().Context())
	s.Require().NoError(err)
	s.True(exists)
}

func (s *MediaUploadRepositoryTestSuite) TestConsume_Expired_NotFound() {
	user, err := SetupUser(s.client, s.T().Context())
	s.Require().NoError(err)

	expired, err := s.client.MediaUpload.Create().
		SetOwnerID(user.ID).
		SetPurpose(mediaupload.PurposeMenuItemImage).
		SetObjectKey("uploads/" + uuid.NewString()).
		SetFinalKey("media/" + uuid.NewString()).
		SetExpiresAt(time.Now().Add(-time.Hour)).
		Save(s.T().Context())
	s.Require().NoError(err)

	repo := repos.NewEntMediaUploadRepository(s.client)
	_, err = repo.Consume(s.T().Context(), user.ID, expired.ID, repos.ConsumeMediaUploadParams{
		StorageKey:  "media/" + uuid.NewString(),
		ContentType: "image/png",
		SizeBytes:   1024,
	})
	s.Require().Error(err)
	s.ErrorIs(err, apperr.ErrNotFound)
}
