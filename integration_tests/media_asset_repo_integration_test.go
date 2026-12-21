package integration_tests

import (
	"testing"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

// MediaAssetRepositoryTestSuite exercises MediaAssetRepository directly
// against a real Postgres instance — see MediaUploadRepositoryTestSuite for
// why this bypasses the (nonexistent) HTTP layer.
type MediaAssetRepositoryTestSuite struct {
	IntegrationTestSuite
}

func TestMediaAssetRepositoryTestSuite(t *testing.T) {
	suite.Run(t, new(MediaAssetRepositoryTestSuite))
}

func (s *MediaAssetRepositoryTestSuite) TestGetByID() {
	asset, err := SetupMediaAsset(s.client, s.T().Context())
	s.Require().NoError(err)

	repo := repos.NewEntMediaAssetRepository(s.client)

	byID, err := repo.GetByID(s.T().Context(), asset.ID)
	s.Require().NoError(err)
	s.Equal(asset.StorageKey, byID.StorageKey)
}

func (s *MediaAssetRepositoryTestSuite) TestGetByID_NotFound() {
	repo := repos.NewEntMediaAssetRepository(s.client)
	_, err := repo.GetByID(s.T().Context(), uuid.New())
	s.Require().Error(err)
	s.ErrorIs(err, apperr.ErrNotFound)
}

func (s *MediaAssetRepositoryTestSuite) TestDelete_SoftDeletesAndHidesFromGetByID() {
	asset, err := SetupMediaAsset(s.client, s.T().Context())
	s.Require().NoError(err)

	repo := repos.NewEntMediaAssetRepository(s.client)
	err = repo.Delete(s.T().Context(), asset.ID)
	s.Require().NoError(err)

	_, err = repo.GetByID(s.T().Context(), asset.ID)
	s.Require().Error(err)
	s.ErrorIs(err, apperr.ErrNotFound)

	// The row itself still exists, just marked deleted — this is a soft
	// delete, not a hard delete; orphan/storage cleanup is a later stage.
	raw, err := s.client.MediaAsset.Get(s.T().Context(), asset.ID)
	s.Require().NoError(err)
	s.Equal("deleted", raw.Status.String())
}

func (s *MediaAssetRepositoryTestSuite) TestDelete_AlreadyDeleted_NotFound() {
	asset, err := SetupMediaAsset(s.client, s.T().Context())
	s.Require().NoError(err)

	repo := repos.NewEntMediaAssetRepository(s.client)
	s.Require().NoError(repo.Delete(s.T().Context(), asset.ID))

	err = repo.Delete(s.T().Context(), asset.ID)
	s.Require().Error(err)
	s.ErrorIs(err, apperr.ErrNotFound)
}
