package integration_tests

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

const modifierAPIBase = "/api/modifiers"

type ModifierTestSuite struct {
	IntegrationTestSuite
}

func TestModifierTestSuite(t *testing.T) {
	suite.Run(t, new(ModifierTestSuite))
}

func modifierURL(id uuid.UUID) string {
	return modifierAPIBase + "/" + id.String()
}

func (s *ModifierTestSuite) setupModifier(restaurant *ent.Restaurant) *ent.Modifier {
	modifier, err := CreateModifierForRestaurant(s.client, s.T().Context(), restaurant)
	s.Require().NoError(err)
	return modifier
}

func (s *ModifierTestSuite) TestCreateModifier() {
	restaurant := s.setupRestaurant()
	body := func(restaurantID uuid.UUID) string {
		return fmt.Sprintf(`{"name": "Size", "required": true, "max": 1, "restaurant_id": %q}`, restaurantID)
	}

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierAPIBase, body(restaurant.ID))

		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		created := decodeData[dto.Modifier](s, w)
		s.NotEqual(uuid.Nil, created.ID)
		s.Equal("Size", created.Name)
		s.True(created.Required)
		s.Equal(1, created.Max)
		s.Equal(restaurant.ID, created.RestaurantID)
	})

	s.Run("OtherOwnersRestaurant_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodPost, modifierAPIBase, body(restaurant.ID))
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("UnknownRestaurant_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierAPIBase, body(uuid.New()))
		s.Equal(http.StatusNotFound, w.Code)
	})
}

func (s *ModifierTestSuite) TestGetModifier() {
	restaurant := s.setupRestaurant()
	modifier := s.setupModifier(restaurant)

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, modifierURL(modifier.ID), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		got := decodeData[dto.Modifier](s, w)
		s.Equal(modifier.ID, got.ID)
		s.Equal(modifier.Name, got.Name)
	})

	s.Run("Unknown_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, modifierURL(uuid.New()), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("InvalidID_BadRequest", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, modifierAPIBase+"/invalid-id", nil)
		s.Equal(http.StatusBadRequest, w.Code)
	})

	s.Run("OtherOwner_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodGet, modifierURL(modifier.ID), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})
}

func (s *ModifierTestSuite) TestListModifiers() {
	restaurant := s.setupRestaurant()
	modifier := s.setupModifier(restaurant)
	otherRestaurant := s.setupRestaurant()
	s.setupModifier(otherRestaurant)
	listURL := modifierAPIBase + "?restaurant_id=" + restaurant.ID.String()

	s.Run("OnlyThatRestaurant", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, listURL, nil)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		modifiers := decodeData[[]dto.Modifier](s, w)
		s.Require().Len(modifiers, 1)
		s.Equal(modifier.ID, modifiers[0].ID)
	})

	s.Run("OtherOwner_NotFound", func() {
		w := s.request(otherRestaurant.OwnerID, http.MethodGet, listURL, nil)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("MissingRestaurantID_BadRequest", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, modifierAPIBase, nil)
		s.Equal(http.StatusBadRequest, w.Code)
	})
}

func (s *ModifierTestSuite) TestUpdateModifier() {
	restaurant := s.setupRestaurant()
	modifier := s.setupModifier(restaurant)

	s.Run("Partial", func() {
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierURL(modifier.ID), `{"name": "Updated"}`)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		updated := decodeData[dto.Modifier](s, w)
		s.Equal("Updated", updated.Name)
		s.Equal(modifier.Max, updated.Max)
	})

	s.Run("Unknown_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierURL(uuid.New()), `{"name": "Updated"}`)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("OtherOwner_NotFoundAndUnchanged", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodPatch, modifierURL(modifier.ID), `{"name": "Hijacked"}`)
		s.Equal(http.StatusNotFound, w.Code)

		stored, err := s.client.Modifier.Get(s.T().Context(), modifier.ID)
		s.Require().NoError(err)
		s.Equal("Updated", stored.Name)
	})

	s.Run("CannotMoveToAnotherRestaurant", func() {
		body := fmt.Sprintf(`{"restaurant_id": %q}`, s.setupRestaurant().ID)
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierURL(modifier.ID), body)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		s.Equal(restaurant.ID, decodeData[dto.Modifier](s, w).RestaurantID)
	})
}

// The service has already found the row by the time it updates it, so only the
// repo can show what happens when it is gone or out of scope.
func (s *ModifierTestSuite) TestUpdateModifier_RepoNotFound() {
	repo := repos.NewEntModifierRepository(s.client)
	_, err := repo.Update(s.T().Context(), s.setupRestaurant().ID, uuid.New(), &dto.UpdateModifierRequest{Name: ptr("Updated")})
	s.ErrorIs(err, apperr.ErrNotFound)
}

func (s *ModifierTestSuite) TestDeleteModifier() {
	restaurant := s.setupRestaurant()
	modifier := s.setupModifier(restaurant)

	s.Run("OtherOwner_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodDelete, modifierURL(modifier.ID), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodDelete, modifierURL(modifier.ID), nil)
		s.Equal(http.StatusNoContent, w.Code)

		w = s.request(restaurant.OwnerID, http.MethodGet, modifierURL(modifier.ID), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})
}

func (s *ModifierTestSuite) TestModifierSharedAcrossMenuItems() {
	ctx := s.T().Context()
	restaurant := s.setupRestaurant()
	first, err := CreateMenuItemForRestaurant(s.client, ctx, restaurant)
	s.Require().NoError(err)
	second, err := CreateMenuItemForRestaurant(s.client, ctx, restaurant)
	s.Require().NoError(err)

	modifier, err := CreateModifierForItem(s.client, ctx, first)
	s.Require().NoError(err)
	s.Require().NoError(s.client.MenuItem.UpdateOne(second).AddModifiers(modifier).Exec(ctx))

	for _, item := range []*ent.MenuItem{first, second} {
		ids, err := item.QueryModifiers().IDs(ctx)
		s.Require().NoError(err)
		s.Equal([]uuid.UUID{modifier.ID}, ids)
	}

	itemIDs, err := modifier.QueryMenuItems().IDs(ctx)
	s.Require().NoError(err)
	s.ElementsMatch([]uuid.UUID{first.ID, second.ID}, itemIDs)
}
