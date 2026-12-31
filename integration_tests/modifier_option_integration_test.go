package integration_tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

// Options have no endpoints of their own: they are saved with their modifier.
type ModifierOptionTestSuite struct {
	IntegrationTestSuite
}

func TestModifierOptionTestSuite(t *testing.T) {
	suite.Run(t, new(ModifierOptionTestSuite))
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

func (s *ModifierOptionTestSuite) getOptions(ownerID uuid.UUID, modifierID uuid.UUID) []dto.ModifierOption {
	w := s.request(ownerID, http.MethodGet, modifierURL(modifierID), nil)
	s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	return decodeData[dto.Modifier](s, w).Options
}

func (s *ModifierOptionTestSuite) TestCreateModifierWithOptions() {
	restaurant := s.setupRestaurant()
	body := func(options string) string {
		return fmt.Sprintf(`{"name": "Size", "restaurant_id": %q, "options": %s}`, restaurant.ID, options)
	}

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierAPIBase, body(`[
			{"name": "Large", "price": 2, "available": false, "pre_select": true, "max_quantity": 3},
			{"name": "No cheese", "price": -1}
		]`))

		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		created := decodeData[dto.Modifier](s, w)
		s.Require().Len(created.Options, 2)
		large, noCheese := created.Options[0], created.Options[1]
		s.Equal(dto.ModifierOption{
			ID: large.ID, Name: "Large", Price: 2, PreSelect: true, MaxQuantity: 3, ModifierID: created.ID,
		}, large)
		s.Equal(dto.ModifierOption{
			ID: noCheese.ID, Name: "No cheese", Price: -1, Available: true, MaxQuantity: 1, ModifierID: created.ID,
		}, noCheese)
		s.Equal(created.Options, s.getOptions(restaurant.OwnerID, created.ID))
	})

	s.Run("InvalidOption_NothingCreated", func() {
		existing := s.setupOption(s.setupModifier(restaurant))
		before, err := s.client.Modifier.Query().Count(s.T().Context())
		s.Require().NoError(err)

		for name, options := range map[string]string{
			"NoName":          `[{"price": 1}]`,
			"ZeroMaxQuantity": `[{"name": "Egg", "max_quantity": 0}]`,
			"ExistingOption":  fmt.Sprintf(`[{"name": "New"}, {"id": %q, "name": "Stolen"}]`, existing.ID),
		} {
			w := s.request(restaurant.OwnerID, http.MethodPost, modifierAPIBase, body(options))
			s.Equal(http.StatusBadRequest, w.Code, name)
		}

		after, err := s.client.Modifier.Query().Count(s.T().Context())
		s.Require().NoError(err)
		s.Equal(before, after)
	})
}

func (s *ModifierOptionTestSuite) TestUpdateModifierOptions() {
	restaurant := s.setupRestaurant()
	patch := func(modifier *ent.Modifier, body string) (int, dto.Modifier) {
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierURL(modifier.ID), body)
		if w.Code != http.StatusOK {
			return w.Code, dto.Modifier{}
		}
		return w.Code, decodeData[dto.Modifier](s, w)
	}

	s.Run("UpdatesCreatesAndDeletes", func() {
		modifier := s.setupModifier(restaurant)
		kept, removed := s.setupOption(modifier), s.setupOption(modifier)
		otherModifiersOption := s.setupOption(s.setupModifier(restaurant))

		code, updated := patch(modifier, fmt.Sprintf(
			`{"name": "Cup size", "options": [{"id": %q, "name": "A", "price": 5}, {"name": "B"}]}`, kept.ID))

		s.Require().Equal(http.StatusOK, code)
		s.Equal("Cup size", updated.Name)
		s.Require().Len(updated.Options, 2)
		s.Equal(kept.ID, updated.Options[0].ID)
		s.Equal("A", updated.Options[0].Name)
		s.Equal(5.0, updated.Options[0].Price)
		s.Equal("B", updated.Options[1].Name)
		s.Equal(updated.Options, s.getOptions(restaurant.OwnerID, modifier.ID))

		// Soft-deleted, because orders may reference it.
		stored, err := s.client.ModifierOption.Get(s.T().Context(), removed.ID)
		s.Require().NoError(err)
		s.NotNil(stored.DeletedAt)
		stored, err = s.client.ModifierOption.Get(s.T().Context(), otherModifiersOption.ID)
		s.Require().NoError(err)
		s.Nil(stored.DeletedAt)

		code, _ = patch(modifier, fmt.Sprintf(`{"options": [{"id": %q, "name": "Back again"}]}`, removed.ID))
		s.Equal(http.StatusBadRequest, code)
	})

	s.Run("WritesOnlyChangedOptions", func() {
		for field, change := range map[string]string{
			"nothing":      `{}`,
			"name":         `{"name": "Changed"}`,
			"price":        `{"price": 5}`,
			"available":    `{"available": false}`,
			"pre_select":   `{"pre_select": true}`,
			"max_quantity": `{"max_quantity": 2}`,
		} {
			modifier := s.setupModifier(restaurant)
			option := s.setupOption(modifier)
			input := map[string]any{
				"id": option.ID, "name": option.Name, "price": option.Price, "available": option.Available,
				"pre_select": option.PreSelect, "max_quantity": option.MaxQuantity,
			}
			s.Require().NoError(json.Unmarshal([]byte(change), &input))
			body, err := json.Marshal(map[string]any{"options": []any{input}})
			s.Require().NoError(err)
			before, err := s.client.ModifierOption.Get(s.T().Context(), option.ID)
			s.Require().NoError(err)

			code, _ := patch(modifier, string(body))

			s.Require().Equal(http.StatusOK, code, field)
			after, err := s.client.ModifierOption.Get(s.T().Context(), option.ID)
			s.Require().NoError(err)
			s.Equal(field == "nothing", before.UpdateTime.Equal(after.UpdateTime), field)
		}
	})

	s.Run("KeepsTheOrderOfTheList", func() {
		modifier := s.setupModifier(restaurant)
		names := func(options []dto.ModifierOption) []string {
			result := []string{}
			for _, option := range options {
				result = append(result, option.Name)
			}
			return result
		}

		code, updated := patch(modifier, `{"options": [{"name": "Small"}, {"name": "Medium"}, {"name": "Large"}]}`)
		s.Require().Equal(http.StatusOK, code)
		s.Equal([]string{"Small", "Medium", "Large"}, names(updated.Options))

		small, medium, large := updated.Options[0], updated.Options[1], updated.Options[2]
		code, updated = patch(modifier, fmt.Sprintf(
			`{"options": [{"id": %q, "name": "Large"}, {"id": %q, "name": "Small"}, {"name": "Kids"}, {"id": %q, "name": "Medium"}]}`,
			large.ID, small.ID, medium.ID))
		s.Require().Equal(http.StatusOK, code)
		s.Equal([]string{"Large", "Small", "Kids", "Medium"}, names(updated.Options))
		s.Equal(updated.Options, s.getOptions(restaurant.OwnerID, modifier.ID))
	})

	s.Run("EmptyListDeletesAll", func() {
		modifier := s.setupModifier(restaurant)
		s.setupOption(modifier)

		code, updated := patch(modifier, `{"options": []}`)

		s.Equal(http.StatusOK, code)
		s.Equal([]dto.ModifierOption{}, updated.Options)
	})

	s.Run("Rejected_NothingChanged", func() {
		modifier := s.setupModifier(restaurant)
		option := s.setupOption(modifier)
		foreign := s.setupOption(s.setupModifier(restaurant))
		before := s.getOptions(restaurant.OwnerID, modifier.ID)

		for name, options := range map[string]string{
			"AnotherModifiersOption": fmt.Sprintf(`[{"name": "New"}, {"id": %q, "name": "Moved"}]`, foreign.ID),
			"UnknownOption":          fmt.Sprintf(`[{"id": %q, "name": "Ghost"}]`, uuid.New()),
			"ListedTwice":            fmt.Sprintf(`[{"id": %[1]q, "name": "A"}, {"id": %[1]q, "name": "B"}]`, option.ID),
			"NoName":                 fmt.Sprintf(`[{"id": %q}]`, option.ID),
		} {
			code, _ := patch(modifier, fmt.Sprintf(`{"name": "Changed", "options": %s}`, options))
			s.Equal(http.StatusBadRequest, code, name)
		}

		s.Equal(before, s.getOptions(restaurant.OwnerID, modifier.ID))
		stored, err := s.client.Modifier.Get(s.T().Context(), modifier.ID)
		s.Require().NoError(err)
		s.Equal(modifier.Name, stored.Name)
	})

	s.Run("OtherOwner_NotFoundAndUnchanged", func() {
		modifier := s.setupModifier(restaurant)
		option := s.setupOption(modifier)

		w := s.request(s.setupRestaurant().OwnerID, http.MethodPatch, modifierURL(modifier.ID), `{"options": []}`)

		s.Equal(http.StatusNotFound, w.Code)
		options := s.getOptions(restaurant.OwnerID, modifier.ID)
		s.Require().Len(options, 1)
		s.Equal(option.ID, options[0].ID)
	})
}
