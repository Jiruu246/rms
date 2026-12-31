package integration_tests

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/pkg/pagination"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

const menuItemAPIBase = "/api/menu-items"

type MenuItemTestSuite struct {
	IntegrationTestSuite
}

func TestMenuItemTestSuite(t *testing.T) {
	suite.Run(t, new(MenuItemTestSuite))
}

func menuItemURL(id uuid.UUID) string {
	return menuItemAPIBase + "/" + id.String()
}

func (s *MenuItemTestSuite) setupMenuItem(restaurant *ent.Restaurant) *ent.MenuItem {
	item, err := CreateMenuItemForRestaurant(s.client, s.T().Context(), restaurant)
	s.Require().NoError(err)
	return item
}

func (s *MenuItemTestSuite) setupCategory(restaurant *ent.Restaurant) *ent.Category {
	category, err := s.client.Category.Create().
		SetName("Drinks").
		SetRestaurant(restaurant).
		Save(s.T().Context())
	s.Require().NoError(err)
	return category
}

func (s *MenuItemTestSuite) TestCreateMenuItem() {
	restaurant := s.setupRestaurant()
	body := fmt.Sprintf(`{"name": "Flat white", "description": "Double shot", "price": 9.99, "is_available": true, "restaurant_id": %q}`, restaurant.ID)

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, menuItemAPIBase, body)

		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		created := decodeData[dto.MenuItem](s, w)
		s.Equal("Flat white", created.Name)
		s.Equal("Double shot", created.Description)
		s.Equal(9.99, created.Price)
		s.True(created.IsAvailable)
		s.Equal(restaurant.ID, created.RestaurantID)
	})

	s.Run("OtherOwnersRestaurant_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodPost, menuItemAPIBase, body)
		s.Equal(http.StatusNotFound, w.Code)
	})
}

func (s *MenuItemTestSuite) TestGetMenuItem() {
	restaurant := s.setupRestaurant()
	item := s.setupMenuItem(restaurant)

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, menuItemURL(item.ID), nil)

		s.Require().Equal(http.StatusOK, w.Code)
		got := decodeData[dto.MenuItem](s, w)
		s.Equal(item.ID, got.ID)
		s.Equal(item.Name, got.Name)
		s.Equal(item.Description, got.Description)
		s.Equal(item.Price, got.Price)
	})

	s.Run("Unknown_NotFound", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, menuItemURL(uuid.New()), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("InvalidID_BadRequest", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, menuItemAPIBase+"/invalid-id", nil)
		s.Equal(http.StatusBadRequest, w.Code)
	})

	s.Run("OtherOwner_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodGet, menuItemURL(item.ID), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})
}

func (s *MenuItemTestSuite) TestGetMenuItemModifiers() {
	ctx := s.T().Context()
	restaurant := s.setupRestaurant()

	s.Run("IncludesModifiersAndTheirOptions", func() {
		item := s.setupMenuItem(restaurant)
		size, err := CreateModifierForItem(s.client, ctx, item)
		s.Require().NoError(err)
		option, err := CreateModifierOptionForModifier(s.client, ctx, size)
		s.Require().NoError(err)
		empty, err := CreateModifierForItem(s.client, ctx, item)
		s.Require().NoError(err)
		_, err = CreateModifierForRestaurant(s.client, ctx, restaurant) // not on this item
		s.Require().NoError(err)

		w := s.request(restaurant.OwnerID, http.MethodGet, menuItemURL(item.ID), nil)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())

		options := map[uuid.UUID][]dto.ModifierOption{}
		for _, m := range decodeData[dto.MenuItem](s, w).Modifiers {
			options[m.ID] = m.Options
		}
		s.Require().Len(options, 2)
		s.Require().Len(options[size.ID], 1)
		s.Equal(option.ID, options[size.ID][0].ID)
		s.Equal(option.Price, options[size.ID][0].Price)
		s.Equal([]dto.ModifierOption{}, options[empty.ID])
	})

	s.Run("NoModifiers_ReturnsEmptyArray", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, menuItemURL(s.setupMenuItem(restaurant).ID), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		s.Contains(w.Body.String(), `"modifiers":[]`)
	})
}

func (s *MenuItemTestSuite) TestAttachAndDetachModifier() {
	ctx := s.T().Context()
	restaurant := s.setupRestaurant()
	item, sibling := s.setupMenuItem(restaurant), s.setupMenuItem(restaurant)
	modifier, err := CreateModifierForRestaurant(s.client, ctx, restaurant)
	s.Require().NoError(err)
	otherRestaurant := s.setupRestaurant()
	foreign, err := CreateModifierForRestaurant(s.client, ctx, otherRestaurant)
	s.Require().NoError(err)

	linkURL := func(itemID, modifierID uuid.UUID) string {
		return menuItemURL(itemID) + "/modifiers/" + modifierID.String()
	}
	attached := func(itemID uuid.UUID) []uuid.UUID {
		w := s.request(restaurant.OwnerID, http.MethodGet, menuItemURL(itemID), nil)
		s.Require().Equal(http.StatusOK, w.Code)
		ids := []uuid.UUID{}
		for _, m := range decodeData[dto.MenuItem](s, w).Modifiers {
			ids = append(ids, m.ID)
		}
		return ids
	}

	s.Run("AttachToSeveralItems_Idempotent", func() {
		for _, id := range []uuid.UUID{item.ID, item.ID, sibling.ID} {
			w := s.request(restaurant.OwnerID, http.MethodPut, linkURL(id, modifier.ID), nil)
			s.Require().Equal(http.StatusNoContent, w.Code, w.Body.String())
		}
		s.Equal([]uuid.UUID{modifier.ID}, attached(item.ID))
		s.Equal([]uuid.UUID{modifier.ID}, attached(sibling.ID))
	})

	s.Run("Rejected", func() {
		deleted, err := CreateModifierForRestaurant(s.client, ctx, restaurant)
		s.Require().NoError(err)
		w := s.request(restaurant.OwnerID, http.MethodDelete, modifierURL(deleted.ID), nil)
		s.Require().Equal(http.StatusNoContent, w.Code)

		cases := map[string]struct {
			userID   uuid.UUID
			method   string
			url      string
			expected int
		}{
			"OtherRestaurantsModifier": {restaurant.OwnerID, http.MethodPut, linkURL(item.ID, foreign.ID), http.StatusNotFound},
			"DeletedModifier":          {restaurant.OwnerID, http.MethodPut, linkURL(item.ID, deleted.ID), http.StatusNotFound},
			"UnknownItem":              {restaurant.OwnerID, http.MethodPut, linkURL(uuid.New(), modifier.ID), http.StatusNotFound},
			"InvalidModifierID":        {restaurant.OwnerID, http.MethodPut, menuItemURL(item.ID) + "/modifiers/nope", http.StatusBadRequest},
			"AttachToOthersItem":       {otherRestaurant.OwnerID, http.MethodPut, linkURL(item.ID, foreign.ID), http.StatusNotFound},
			"DetachFromOthersItem":     {otherRestaurant.OwnerID, http.MethodDelete, linkURL(item.ID, modifier.ID), http.StatusNotFound},
		}
		for name, tt := range cases {
			s.Equal(tt.expected, s.request(tt.userID, tt.method, tt.url, nil).Code, name)
		}
		s.Equal([]uuid.UUID{modifier.ID}, attached(item.ID))
	})

	s.Run("DetachFromOneItem_Idempotent", func() {
		for range 2 {
			w := s.request(restaurant.OwnerID, http.MethodDelete, linkURL(item.ID, modifier.ID), nil)
			s.Require().Equal(http.StatusNoContent, w.Code, w.Body.String())
		}
		s.Empty(attached(item.ID))
		s.Equal([]uuid.UUID{modifier.ID}, attached(sibling.ID))
	})
}

func (s *MenuItemTestSuite) TestListMenuItems() {
	restaurant := s.setupRestaurant()
	category := s.setupCategory(restaurant)
	first := s.setupMenuItem(restaurant)
	second := s.setupMenuItem(restaurant)
	third, err := s.setupMenuItem(restaurant).Update().SetCategory(category).Save(s.T().Context())
	s.Require().NoError(err)
	otherRestaurant := s.setupRestaurant()
	s.setupMenuItem(otherRestaurant)

	listURL := menuItemAPIBase + "?limit=2&restaurant_id=" + restaurant.ID.String()

	s.Run("PagesNewestFirstWithinRestaurant", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, listURL, nil)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		page1 := decodeData[pagination.PageResponse[dto.MenuItemListItem]](s, w)
		s.Require().Len(page1.Data, 2)
		s.Equal([]uuid.UUID{third.ID, second.ID}, []uuid.UUID{page1.Data[0].ID, page1.Data[1].ID})
		s.Equal(&dto.MenuItemCategory{ID: category.ID, Name: "Drinks"}, page1.Data[0].Category)
		s.Equal(third.Name, page1.Data[0].Name)
		s.Equal(third.Price, page1.Data[0].Price)
		s.Equal(third.IsAvailable, page1.Data[0].IsAvailable)
		s.Nil(page1.Data[1].Category)
		s.True(page1.HasMore)

		w = s.request(restaurant.OwnerID, http.MethodGet, listURL+"&cursor="+page1.NextCursor, nil)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		page2 := decodeData[pagination.PageResponse[dto.MenuItemListItem]](s, w)
		s.Require().Len(page2.Data, 1)
		s.Equal(first.ID, page2.Data[0].ID)
		s.False(page2.HasMore)
	})

	s.Run("EmptyRestaurant_ReturnsEmptyArray", func() {
		empty := s.setupRestaurant()
		w := s.request(empty.OwnerID, http.MethodGet, menuItemAPIBase+"?restaurant_id="+empty.ID.String(), nil)
		s.Equal(http.StatusOK, w.Code)
		s.Contains(w.Body.String(), `"data":[]`)
	})

	s.Run("MissingRestaurantID_BadRequest", func() {
		w := s.request(restaurant.OwnerID, http.MethodGet, menuItemAPIBase, nil)
		s.Equal(http.StatusBadRequest, w.Code)
	})

	s.Run("OtherRestaurant_NotFound", func() {
		w := s.request(otherRestaurant.OwnerID, http.MethodGet, listURL, nil)
		s.Equal(http.StatusNotFound, w.Code)
	})
}

func (s *MenuItemTestSuite) TestUpdateMenuItem() {
	restaurant := s.setupRestaurant()
	item := s.setupMenuItem(restaurant)

	s.Run("Partial", func() {
		w := s.request(restaurant.OwnerID, http.MethodPatch, menuItemURL(item.ID), `{"name": "Updated", "price": 29.99}`)

		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		updated := decodeData[dto.MenuItem](s, w)
		s.Equal("Updated", updated.Name)
		s.Equal(29.99, updated.Price)
		s.Equal(item.Description, updated.Description)
	})

	s.Run("OtherOwner_NotFoundAndUnchanged", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodPatch, menuItemURL(item.ID), `{"name": "Hijacked"}`)
		s.Equal(http.StatusNotFound, w.Code)

		stored, err := s.client.MenuItem.Get(s.T().Context(), item.ID)
		s.Require().NoError(err)
		s.Equal("Updated", stored.Name)
	})
}

func (s *MenuItemTestSuite) TestDeleteMenuItem() {
	restaurant := s.setupRestaurant()
	item := s.setupMenuItem(restaurant)

	s.Run("OtherOwner_NotFound", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodDelete, menuItemURL(item.ID), nil)
		s.Equal(http.StatusNotFound, w.Code)
	})

	s.Run("Success", func() {
		w := s.request(restaurant.OwnerID, http.MethodDelete, menuItemURL(item.ID), nil)
		s.Equal(http.StatusNoContent, w.Code)

		for method, body := range map[string]any{
			http.MethodGet:    nil,
			http.MethodPatch:  `{"name": "Back again"}`,
			http.MethodDelete: nil,
		} {
			w = s.request(restaurant.OwnerID, method, menuItemURL(item.ID), body)
			s.Equal(http.StatusNotFound, w.Code, method)
		}
	})

	s.Run("HiddenFromList", func() {
		kept := s.setupMenuItem(restaurant)

		w := s.request(restaurant.OwnerID, http.MethodGet, menuItemAPIBase+"?restaurant_id="+restaurant.ID.String(), nil)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		page := decodeData[pagination.PageResponse[dto.MenuItemListItem]](s, w)
		s.Require().Len(page.Data, 1)
		s.Equal(kept.ID, page.Data[0].ID)
	})

	s.Run("AlreadyOrdered_KeepsOrderHistory", func() {
		ordered := s.setupMenuItem(restaurant)
		order, err := SetupOrder(s.client, s.T().Context())
		s.Require().NoError(err)
		orderItem, err := s.client.OrderItem.Create().
			SetOrder(order).
			SetMenuItem(ordered).
			SetQuantity(1).
			SetItemName(ordered.Name).
			SetItemPrice(ordered.Price).
			Save(s.T().Context())
		s.Require().NoError(err)

		w := s.request(restaurant.OwnerID, http.MethodDelete, menuItemURL(ordered.ID), nil)
		s.Equal(http.StatusNoContent, w.Code)

		stored, err := orderItem.QueryMenuItem().Only(s.T().Context())
		s.Require().NoError(err)
		s.Equal(ordered.ID, stored.ID)
		s.NotNil(stored.DeletedAt)
	})
}

func (s *MenuItemTestSuite) TestMenuItemValidation() {
	restaurant := s.setupRestaurant()
	item := s.setupMenuItem(restaurant)

	createCases := map[string]struct {
		fields   string
		expected int
	}{
		"FreeItem":      {`"name": "Tap water", "price": 0`, http.StatusCreated},
		"MissingPrice":  {`"name": "Tap water"`, http.StatusBadRequest},
		"NegativePrice": {`"name": "Tap water", "price": -1`, http.StatusBadRequest},
		"EmptyName":     {`"name": "", "price": 1`, http.StatusBadRequest},
	}
	for name, tt := range createCases {
		s.Run("Create_"+name, func() {
			body := fmt.Sprintf(`{%s, "restaurant_id": %q}`, tt.fields, restaurant.ID)
			w := s.request(restaurant.OwnerID, http.MethodPost, menuItemAPIBase, body)
			s.Equal(tt.expected, w.Code, w.Body.String())
		})
	}

	updateCases := map[string]struct {
		body     string
		expected int
	}{
		"FreeItem":      {`{"price": 0}`, http.StatusOK},
		"NegativePrice": {`{"price": -1}`, http.StatusBadRequest},
		"EmptyName":     {`{"name": ""}`, http.StatusBadRequest},
	}
	for name, tt := range updateCases {
		s.Run("Update_"+name, func() {
			w := s.request(restaurant.OwnerID, http.MethodPatch, menuItemURL(item.ID), tt.body)
			s.Equal(tt.expected, w.Code, w.Body.String())
		})
	}
}

func (s *MenuItemTestSuite) TestMenuItemCategory() {
	restaurant := s.setupRestaurant()
	category := s.setupCategory(restaurant)
	foreignCategory := s.setupCategory(s.setupRestaurant())
	createBody := func(categoryID string) string {
		return fmt.Sprintf(`{"name": "Latte", "price": 5, "restaurant_id": %q, "category_id": %s}`, restaurant.ID, categoryID)
	}

	s.Run("CreateUncategorized", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, menuItemAPIBase, createBody("null"))
		s.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		s.Nil(decodeData[dto.MenuItem](s, w).CategoryID)
	})

	s.Run("CreateWithAnotherRestaurantsCategory_BadRequest", func() {
		w := s.request(restaurant.OwnerID, http.MethodPost, menuItemAPIBase, createBody(fmt.Sprintf("%q", foreignCategory.ID)))
		s.Equal(http.StatusBadRequest, w.Code)
	})

	s.Run("SetKeepThenClear", func() {
		item := s.setupMenuItem(restaurant)
		patch := func(body string) *uuid.UUID {
			w := s.request(restaurant.OwnerID, http.MethodPatch, menuItemURL(item.ID), body)
			s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
			return decodeData[dto.MenuItem](s, w).CategoryID
		}

		s.Equal(&category.ID, patch(fmt.Sprintf(`{"category_id": %q}`, category.ID)))
		s.Equal(&category.ID, patch(`{"name": "Renamed"}`), "omitting category_id must keep it")
		s.Nil(patch(`{"category_id": null}`))
	})

	s.Run("UpdateToAnotherRestaurantsCategory_BadRequest", func() {
		item := s.setupMenuItem(restaurant)
		w := s.request(restaurant.OwnerID, http.MethodPatch, menuItemURL(item.ID), fmt.Sprintf(`{"category_id": %q}`, foreignCategory.ID))
		s.Equal(http.StatusBadRequest, w.Code)
	})
}
