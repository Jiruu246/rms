package integration_tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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
		return fmt.Sprintf(`{"name": "Size", "min_select": 1, "max_select": 2, "restaurant_id": %q}`, restaurantID)
	}

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierAPIBase, body(restaurant.ID))

		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		created := decodeData[dto.Modifier](s, w)
		s.NotEqual(uuid.Nil, created.ID)
		s.Equal("Size", created.Name)
		s.Equal(1, created.MinSelect)
		s.Equal(2, created.MaxSelect)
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

func (s *ModifierTestSuite) TestModifierSelectLimits() {
	restaurant := s.setupRestaurant()

	s.Run("DefaultsToOptionalSingleChoice", func() {
		body := fmt.Sprintf(`{"name": "Size", "restaurant_id": %q}`, restaurant.ID)
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierAPIBase, body)
		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		created := decodeData[dto.Modifier](s, w)
		s.Equal(0, created.MinSelect)
		s.Equal(1, created.MaxSelect)
	})

	// Updates start from min_select 0, max_select 1.
	cases := map[string]struct {
		limits         string
		create, update int
	}{
		"ExactlyTwo":     {`"min_select": 2, "max_select": 2`, http.StatusCreated, http.StatusOK},
		"MinAboveMax":    {`"min_select": 3, "max_select": 2`, http.StatusBadRequest, http.StatusBadRequest},
		"MinAboveOldMax": {`"min_select": 2`, http.StatusBadRequest, http.StatusBadRequest},
		"NegativeMin":    {`"min_select": -1`, http.StatusBadRequest, http.StatusBadRequest},
		"ZeroMax":        {`"max_select": 0`, http.StatusBadRequest, http.StatusBadRequest},
	}
	for name, tt := range cases {
		s.Run(name, func() {
			body := fmt.Sprintf(`{"name": "Size", %s, "restaurant_id": %q}`, tt.limits, restaurant.ID)
			w := s.request(restaurant.OwnerID, http.MethodPost, modifierAPIBase, body)
			s.Equal(tt.create, w.Code, w.Body.String())

			w = s.request(restaurant.OwnerID, http.MethodPatch, modifierURL(s.setupModifier(restaurant).ID), "{"+tt.limits+"}")
			s.Equal(tt.update, w.Code, w.Body.String())
		})
	}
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
		s.Equal([]dto.ModifierOption{}, got.Options)
	})

	s.Run("IncludesOptionsThatAreNotDeleted", func() {
		withOptions := s.setupModifier(restaurant)
		kept, err := CreateModifierOptionForModifier(s.client, s.T().Context(), withOptions)
		s.Require().NoError(err)
		deleted, err := CreateModifierOptionForModifier(s.client, s.T().Context(), withOptions)
		s.Require().NoError(err)
		w := s.request(restaurant.OwnerID, http.MethodDelete, modifierOptionURL(withOptions.ID, deleted.ID), nil)
		s.Require().Equal(http.StatusNoContent, w.Code)

		w = s.request(restaurant.OwnerID, http.MethodGet, modifierURL(withOptions.ID), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		got := decodeData[dto.Modifier](s, w)
		s.Require().Len(got.Options, 1)
		s.Equal(kept.ID, got.Options[0].ID)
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
	option, err := CreateModifierOptionForModifier(s.client, s.T().Context(), modifier)
	s.Require().NoError(err)
	otherRestaurant := s.setupRestaurant()
	s.setupModifier(otherRestaurant)
	listURL := modifierAPIBase + "?restaurant_id=" + restaurant.ID.String()

	s.Run("OnlyThatRestaurant", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, listURL, nil)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		modifiers := decodeData[[]dto.Modifier](s, w)
		s.Require().Len(modifiers, 1)
		s.Equal(modifier.ID, modifiers[0].ID)
		s.Require().Len(modifiers[0].Options, 1)
		s.Equal(option.ID, modifiers[0].Options[0].ID)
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
	option, err := CreateModifierOptionForModifier(s.client, s.T().Context(), modifier)
	s.Require().NoError(err)

	s.Run("Partial", func() {
		w := s.request(restaurant.OwnerID, http.MethodPatch, modifierURL(modifier.ID), `{"name": "Updated"}`)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		updated := decodeData[dto.Modifier](s, w)
		s.Equal("Updated", updated.Name)
		s.Equal(modifier.MaxSelect, updated.MaxSelect)
		s.Require().Len(updated.Options, 1)
		s.Equal(option.ID, updated.Options[0].ID)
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

		for method, body := range map[string]any{
			http.MethodGet:    nil,
			http.MethodPatch:  `{"name": "Back again"}`,
			http.MethodDelete: nil,
		} {
			w = s.request(restaurant.OwnerID, method, modifierURL(modifier.ID), body)
			s.Equal(http.StatusNotFound, w.Code, method)
		}

		w = s.request(restaurant.OwnerID, http.MethodGet, modifierAPIBase+"?restaurant_id="+restaurant.ID.String(), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		s.Empty(decodeData[[]dto.Modifier](s, w))
	})
}

func (s *ModifierTestSuite) TestDeleteModifier_WithOrderedOption() {
	ctx := s.T().Context()
	restaurant := s.setupRestaurant()
	item, err := CreateMenuItemForRestaurant(s.client, ctx, restaurant)
	s.Require().NoError(err)
	modifier, err := CreateModifierForItem(s.client, ctx, item)
	s.Require().NoError(err)
	s.Require().NoError(modifier.Update().SetMinSelect(1).Exec(ctx))
	option, err := CreateModifierOptionForModifier(s.client, ctx, modifier)
	s.Require().NoError(err)
	other, err := CreateModifierOptionForModifier(s.client, ctx, s.setupModifier(restaurant))
	s.Require().NoError(err)

	order := func(modifiers string) *httptest.ResponseRecorder {
		return s.request(restaurant.OwnerID, http.MethodPost, "/api/orders", fmt.Sprintf(
			`{"order_type": "DINE_IN", "restaurant_id": %q, "order_items": [{"menu_item_id": %q, "quantity": 1, "modifiers": [%s]}]}`,
			restaurant.ID, item.ID, modifiers))
	}
	withOption := fmt.Sprintf(`{"modifier_id": %q, "quantity": 1}`, option.ID)
	w := order(withOption)
	s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	placed := decodeData[dto.Order](s, w)

	w = s.request(restaurant.OwnerID, http.MethodDelete, modifierURL(modifier.ID), nil)
	s.Require().Equal(http.StatusNoContent, w.Code, w.Body.String())

	s.Run("DeletesOnlyItsOptions", func() {
		stored, err := s.client.ModifierOption.Get(ctx, option.ID)
		s.Require().NoError(err)
		s.NotNil(stored.DeletedAt)
		stored, err = s.client.ModifierOption.Get(ctx, other.ID)
		s.Require().NoError(err)
		s.Nil(stored.DeletedAt)
	})

	s.Run("TakenOffTheMenuItem", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, menuItemURL(item.ID), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		s.Empty(decodeData[dto.MenuItem](s, w).Modifiers)
		links, err := item.QueryModifiers().Count(ctx)
		s.Require().NoError(err)
		s.Zero(links)
	})

	s.Run("NoLongerOrderableNorRequired", func() {
		s.Equal(http.StatusBadRequest, order(withOption).Code)
		s.Equal(http.StatusCreated, order("").Code)
	})

	s.Run("PastOrderUnchanged", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, "/api/orders/"+placed.ID.String(), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		s.Equal(placed.OrderItems, decodeData[dto.Order](s, w).OrderItems)
	})

	s.Run("CannotAddOptions_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, modifierOptionsURL(modifier.ID), `{"name": "Late"}`)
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
