package integration_tests

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

type ModifierOptionTestSuite struct {
	IntegrationTestSuite
}

func TestModifierOptionTestSuite(t *testing.T) {
	suite.Run(t, new(ModifierOptionTestSuite))
}

func modifierOptionsURL(modifierID uuid.UUID) string {
	return modifierURL(modifierID) + "/options"
}

func modifierOptionURL(modifierID, id uuid.UUID) string {
	return modifierOptionsURL(modifierID) + "/" + id.String()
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
	optionsURL := modifierOptionsURL(modifier.ID)
	body := `{"name": "Large", "price": 2}`

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, optionsURL, body)

		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		created := decodeData[dto.ModifierOption](s, w)
		s.NotEqual(uuid.Nil, created.ID)
		s.Equal("Large", created.Name)
		s.Equal(2.0, created.Price)
		s.Equal(modifier.ID, created.ModifierID)
	})

	s.Run("NegativePriceIsADiscount", func() {
		body := `{"name": "No cheese", "price": -1}`
		w := s.request(restaurant.OwnerID, http.MethodPost, optionsURL, body)
		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		s.Equal(-1.0, decodeData[dto.ModifierOption](s, w).Price)
	})

	s.Run("MaxQuantity", func() {
		for field, expected := range map[string]int{"": 1, `"max_quantity": 3, `: 3} {
			body := fmt.Sprintf(`{%s"name": "Extra egg"}`, field)
			w := s.request(restaurant.OwnerID, http.MethodPost, optionsURL, body)
			s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
			s.Equal(expected, decodeData[dto.ModifierOption](s, w).MaxQuantity)
		}

		body := `{"max_quantity": 0, "name": "Extra egg"}`
		w := s.request(restaurant.OwnerID, http.MethodPost, optionsURL, body)
		s.Equal(http.StatusBadRequest, w.Code)
	})

	s.Run("Availability", func() {
		for available, expected := range map[string]bool{
			"":                     true,
			`"available": true, `:  true,
			`"available": false, `: false,
		} {
			body := fmt.Sprintf(`{%s"name": "Large"}`, available)
			w := s.request(restaurant.OwnerID, http.MethodPost, optionsURL, body)
			s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
			s.Equal(expected, decodeData[dto.ModifierOption](s, w).Available, body)
		}
	})

	s.Run("OtherOwnersModifier_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodPost, optionsURL, body)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("UnknownModifier_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierOptionsURL(uuid.New()), body)
		s.Equal(http.StatusNotFound, w.Code)
	})
}

func (s *ModifierOptionTestSuite) TestUpdateModifierOption() {
	restaurant := s.setupRestaurant()
	modifier := s.setupModifier(restaurant)
	option := s.setupOption(modifier)

	s.Run("Partial", func() {
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierOptionURL(modifier.ID, option.ID), `{"name": "Updated"}`)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		updated := decodeData[dto.ModifierOption](s, w)
		s.Equal("Updated", updated.Name)
		s.Equal(option.Price, updated.Price)
	})

	s.Run("Unknown_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierOptionURL(modifier.ID, uuid.New()), `{"name": "Updated"}`)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("OtherOwner_NotFoundAndUnchanged", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodPatch, modifierOptionURL(modifier.ID, option.ID), `{"price": 0}`)
		s.Equal(http.StatusNotFound, w.Code)

		stored, err := s.client.ModifierOption.Get(s.T().Context(), option.ID)
		s.Require().NoError(err)
		s.Equal(option.Price, stored.Price)
	})

	s.Run("ThroughAnotherModifier_NotFound", func() {
		other := s.setupModifier(restaurant)
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierOptionURL(other.ID, option.ID), `{"price": 0}`)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("CannotMoveToAnotherModifier", func() {
		body := fmt.Sprintf(`{"modifier_id": %q}`, s.setupModifier(restaurant).ID)
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierOptionURL(modifier.ID, option.ID), body)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		s.Equal(modifier.ID, decodeData[dto.ModifierOption](s, w).ModifierID)
	})
}

func (s *ModifierOptionTestSuite) TestDeleteModifierOption() {
	restaurant := s.setupRestaurant()
	modifier := s.setupModifier(restaurant)
	option := s.setupOption(modifier)
	kept := s.setupOption(modifier)

	s.Run("OtherOwner_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodDelete, modifierOptionURL(modifier.ID, option.ID), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("ThroughAnotherModifier_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodDelete, modifierOptionURL(s.setupModifier(restaurant).ID, option.ID), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodDelete, modifierOptionURL(modifier.ID, option.ID), nil)
		s.Equal(http.StatusNoContent, w.Code)

		for method, body := range map[string]any{
			http.MethodPatch:  `{"name": "Back again"}`,
			http.MethodDelete: nil,
		} {
			w = s.request(restaurant.OwnerID, method, modifierOptionURL(modifier.ID, option.ID), body)
			s.Equal(http.StatusNotFound, w.Code, method)
		}

		w = s.request(restaurant.OwnerID, http.MethodGet, modifierURL(modifier.ID), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		options := decodeData[dto.Modifier](s, w).Options
		s.Require().Len(options, 1)
		s.Equal(kept.ID, options[0].ID)

		stored, err := s.client.ModifierOption.Get(s.T().Context(), option.ID)
		s.Require().NoError(err)
		s.NotNil(stored.DeletedAt)
	})
}
