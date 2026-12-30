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

const modifierOptionAPIBase = "/api/modifiers/options"

type ModifierOptionTestSuite struct {
	IntegrationTestSuite
}

func TestModifierOptionTestSuite(t *testing.T) {
	suite.Run(t, new(ModifierOptionTestSuite))
}

func modifierOptionURL(id uuid.UUID) string {
	return modifierOptionAPIBase + "/" + id.String()
}

func (s *ModifierOptionTestSuite) setupModifier(restaurant *ent.Restaurant) *ent.Modifier {
	modifier, err := CreateModifierForRestaurant(s.client, s.T().Context(), restaurant)
	s.Require().NoError(err)
	return modifier
}

func (s *ModifierOptionTestSuite) setupOption(modifier *ent.Modifier) *ent.ModifierOption {
	option, err := CreateModifierOptionForModifier(s.client, s.T().Context(), modifier)
	s.Require().NoError(err)
	return option
}

func (s *ModifierOptionTestSuite) TestCreateModifierOption() {
	restaurant := s.setupRestaurant()
	modifier := s.setupModifier(restaurant)
	body := func(modifierID uuid.UUID) string {
		return fmt.Sprintf(`{"name": "Large", "price": 2, "available": true, "modifier_id": %q}`, modifierID)
	}

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierOptionAPIBase, body(modifier.ID))

		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		created := decodeData[dto.ModifierOption](s, w)
		s.NotEqual(uuid.Nil, created.ID)
		s.Equal("Large", created.Name)
		s.Equal(2.0, created.Price)
		s.Equal(modifier.ID, created.ModifierID)
	})

	s.Run("NegativePriceIsADiscount", func() {
		body := fmt.Sprintf(`{"name": "No cheese", "price": -1, "modifier_id": %q}`, modifier.ID)
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierOptionAPIBase, body)
		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		s.Equal(-1.0, decodeData[dto.ModifierOption](s, w).Price)
	})

	s.Run("MaxQuantity", func() {
		for field, expected := range map[string]int{"": 1, `"max_quantity": 3, `: 3} {
			body := fmt.Sprintf(`{%s"name": "Extra egg", "modifier_id": %q}`, field, modifier.ID)
			w := s.request(restaurant.OwnerID, http.MethodPost, modifierOptionAPIBase, body)
			s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
			s.Equal(expected, decodeData[dto.ModifierOption](s, w).MaxQuantity)
		}

		body := fmt.Sprintf(`{"max_quantity": 0, "name": "Extra egg", "modifier_id": %q}`, modifier.ID)
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierOptionAPIBase, body)
		s.Equal(http.StatusBadRequest, w.Code)
	})

	s.Run("Availability", func() {
		for available, expected := range map[string]bool{
			"":                     true,
			`"available": true, `:  true,
			`"available": false, `: false,
		} {
			body := fmt.Sprintf(`{%s"name": "Large", "modifier_id": %q}`, available, modifier.ID)
			w := s.request(restaurant.OwnerID, http.MethodPost, modifierOptionAPIBase, body)
			s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
			s.Equal(expected, decodeData[dto.ModifierOption](s, w).Available, body)
		}
	})

	s.Run("OtherOwnersModifier_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodPost, modifierOptionAPIBase, body(modifier.ID))
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("UnknownModifier_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierOptionAPIBase, body(uuid.New()))
		s.Equal(http.StatusNotFound, w.Code)
	})
}

func (s *ModifierOptionTestSuite) TestGetModifierOption() {
	restaurant := s.setupRestaurant()
	option := s.setupOption(s.setupModifier(restaurant))

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, modifierOptionURL(option.ID), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		got := decodeData[dto.ModifierOption](s, w)
		s.Equal(option.ID, got.ID)
		s.Equal(option.Name, got.Name)
	})

	s.Run("Unknown_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, modifierOptionURL(uuid.New()), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("InvalidID_BadRequest", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, modifierOptionAPIBase+"/invalid-id", nil)
		s.Equal(http.StatusBadRequest, w.Code)
	})

	s.Run("OtherOwner_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodGet, modifierOptionURL(option.ID), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})
}

func (s *ModifierOptionTestSuite) TestListModifierOptions() {
	restaurant := s.setupRestaurant()
	modifier := s.setupModifier(restaurant)
	option := s.setupOption(modifier)
	s.setupOption(s.setupModifier(restaurant))
	listURL := modifierOptionAPIBase + "?modifier_id=" + modifier.ID.String()

	s.Run("OnlyThatModifier", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, listURL, nil)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		options := decodeData[[]dto.ModifierOption](s, w)
		s.Require().Len(options, 1)
		s.Equal(option.ID, options[0].ID)
	})

	s.Run("OtherOwner_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodGet, listURL, nil)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("MissingModifierID_BadRequest", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, modifierOptionAPIBase, nil)
		s.Equal(http.StatusBadRequest, w.Code)
	})
}

func (s *ModifierOptionTestSuite) TestUpdateModifierOption() {
	restaurant := s.setupRestaurant()
	option := s.setupOption(s.setupModifier(restaurant))

	s.Run("Partial", func() {
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierOptionURL(option.ID), `{"name": "Updated"}`)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		updated := decodeData[dto.ModifierOption](s, w)
		s.Equal("Updated", updated.Name)
		s.Equal(option.Price, updated.Price)
	})

	s.Run("Unknown_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierOptionURL(uuid.New()), `{"name": "Updated"}`)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("OtherOwner_NotFoundAndUnchanged", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodPatch, modifierOptionURL(option.ID), `{"price": 0}`)
		s.Equal(http.StatusNotFound, w.Code)

		stored, err := s.client.ModifierOption.Get(s.T().Context(), option.ID)
		s.Require().NoError(err)
		s.Equal(option.Price, stored.Price)
	})

	s.Run("MoveWithinRestaurant", func() {
		target := s.setupModifier(restaurant)
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierOptionURL(option.ID), fmt.Sprintf(`{"modifier_id": %q}`, target.ID))
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		s.Equal(target.ID, decodeData[dto.ModifierOption](s, w).ModifierID)
	})

	s.Run("MoveToAnotherRestaurantsModifier_BadRequest", func() {
		foreign := s.setupModifier(s.setupRestaurant())
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierOptionURL(option.ID), fmt.Sprintf(`{"modifier_id": %q}`, foreign.ID))
		s.Equal(http.StatusBadRequest, w.Code)
	})
}

// The service has already found the row by the time it updates it, so only the
// repo can show what happens when it is gone or out of scope.
func (s *ModifierOptionTestSuite) TestUpdateModifierOption_RepoNotFound() {
	repo := repos.NewEntModifierOptionRepository(s.client)
	_, err := repo.Update(s.T().Context(), s.setupRestaurant().ID, uuid.New(), &dto.UpdateModifierOptionRequest{Name: ptr("Updated")})
	s.ErrorIs(err, apperr.ErrNotFound)
}

func (s *ModifierOptionTestSuite) TestDeleteModifierOption() {
	restaurant := s.setupRestaurant()
	modifier := s.setupModifier(restaurant)
	option := s.setupOption(modifier)
	kept := s.setupOption(modifier)

	s.Run("OtherOwner_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodDelete, modifierOptionURL(option.ID), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodDelete, modifierOptionURL(option.ID), nil)
		s.Equal(http.StatusNoContent, w.Code)

		for method, body := range map[string]any{
			http.MethodGet:    nil,
			http.MethodPatch:  `{"name": "Back again"}`,
			http.MethodDelete: nil,
		} {
			w = s.request(restaurant.OwnerID, method, modifierOptionURL(option.ID), body)
			s.Equal(http.StatusNotFound, w.Code, method)
		}

		w = s.request(restaurant.OwnerID, http.MethodGet, modifierOptionAPIBase+"?modifier_id="+modifier.ID.String(), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		options := decodeData[[]dto.ModifierOption](s, w)
		s.Require().Len(options, 1)
		s.Equal(kept.ID, options[0].ID)

		stored, err := s.client.ModifierOption.Get(s.T().Context(), option.ID)
		s.Require().NoError(err)
		s.NotNil(stored.DeletedAt)
	})
}
