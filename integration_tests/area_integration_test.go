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

const areaAPIBase = "/api/areas"

type AreaTestSuite struct {
	IntegrationTestSuite
}

func TestAreaTestSuite(t *testing.T) {
	suite.Run(t, new(AreaTestSuite))
}

func areaURL(id uuid.UUID) string {
	return areaAPIBase + "/" + id.String()
}

func (s *IntegrationTestSuite) setupArea(restaurant *ent.Restaurant) *ent.Area {
	area, err := CreateAreaForRestaurant(s.client, s.T().Context(), restaurant)
	s.Require().NoError(err)
	return area
}

func (s *IntegrationTestSuite) setupTable(area *ent.Area) *ent.DiningTable {
	table, err := CreateTableForArea(s.client, s.T().Context(), area)
	s.Require().NoError(err)
	return table
}

func (s *AreaTestSuite) TestCreateArea() {
	restaurant := s.setupRestaurant()
	create := func(ownerID uuid.UUID, body string) (int, dto.Area) {
		w := s.request(ownerID, http.MethodPost, areaAPIBase, body)
		return w.Code, decodeData[dto.Area](s, w)
	}

	s.Run("Defaults", func() {
		code, area := create(restaurant.OwnerID, fmt.Sprintf(`{"name": "Patio", "restaurant_id": %q}`, restaurant.ID))
		s.Equal(http.StatusCreated, code)
		s.NotEqual(uuid.Nil, area.ID)
		s.Equal(dto.Area{ID: area.ID, Name: "Patio", IsActive: true, RestaurantID: restaurant.ID}, area)
	})

	s.Run("AllFieldsAndDuplicateName", func() {
		code, area := create(restaurant.OwnerID, fmt.Sprintf(`{"name": "Patio", "display_order": 3, "is_active": false, "restaurant_id": %q}`, restaurant.ID))
		s.Equal(http.StatusCreated, code)
		s.Equal(dto.Area{ID: area.ID, Name: "Patio", DisplayOrder: 3, RestaurantID: restaurant.ID}, area)
	})

	for name, body := range map[string]string{
		"MissingName":       fmt.Sprintf(`{"restaurant_id": %q}`, restaurant.ID),
		"MissingRestaurant": `{"name": "Patio"}`,
		"NegativeOrder":     fmt.Sprintf(`{"name": "Patio", "display_order": -1, "restaurant_id": %q}`, restaurant.ID),
	} {
		s.Run(name+"_BadRequest", func() {
			code, _ := create(restaurant.OwnerID, body)
			s.Equal(http.StatusBadRequest, code)
		})
	}

	s.Run("OtherOwner_NotFound", func() {
		code, _ := create(s.setupRestaurant().OwnerID, fmt.Sprintf(`{"name": "Patio", "restaurant_id": %q}`, restaurant.ID))
		s.Equal(http.StatusNotFound, code)
	})
}

func (s *AreaTestSuite) TestGetArea() {
	restaurant := s.setupRestaurant()
	area := s.setupArea(restaurant)

	w := s.request(restaurant.OwnerID, http.MethodGet, areaURL(area.ID), nil)
	s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	s.Equal(area.ID, decodeData[dto.Area](s, w).ID)

	s.Equal(http.StatusNotFound, s.request(s.setupRestaurant().OwnerID, http.MethodGet, areaURL(area.ID), nil).Code)
	s.Equal(http.StatusNotFound, s.request(restaurant.OwnerID, http.MethodGet, areaURL(uuid.New()), nil).Code)
	s.Equal(http.StatusBadRequest, s.request(restaurant.OwnerID, http.MethodGet, areaAPIBase+"/invalid-id", nil).Code)
}

func (s *AreaTestSuite) TestListAreas() {
	restaurant := s.setupRestaurant()
	ctx := s.T().Context()
	last := s.setupArea(restaurant).Update().SetName("A").SetDisplayOrder(2).SaveX(ctx)
	second := s.setupArea(restaurant).Update().SetName("C").SetDisplayOrder(1).SaveX(ctx)
	first := s.setupArea(restaurant).Update().SetName("B").SetDisplayOrder(1).SaveX(ctx)
	other := s.setupRestaurant()
	s.setupArea(other)
	listURL := areaAPIBase + "?restaurant_id=" + restaurant.ID.String()

	w := s.request(restaurant.OwnerID, http.MethodGet, listURL, nil)
	s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	var ids []uuid.UUID
	for _, area := range decodeData[[]dto.Area](s, w) {
		ids = append(ids, area.ID)
	}
	s.Equal([]uuid.UUID{first.ID, second.ID, last.ID}, ids)

	s.Equal(http.StatusNotFound, s.request(other.OwnerID, http.MethodGet, listURL, nil).Code)
	s.Equal(http.StatusBadRequest, s.request(restaurant.OwnerID, http.MethodGet, areaAPIBase, nil).Code)
}

func (s *AreaTestSuite) TestUpdateArea() {
	restaurant := s.setupRestaurant()
	area := s.setupArea(restaurant)

	s.Run("PartialAndTablesUnchanged", func() {
		table := s.setupTable(area)
		w := s.request(restaurant.OwnerID, http.MethodPatch, areaURL(area.ID), `{"is_active": false}`)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		updated := decodeData[dto.Area](s, w)
		s.False(updated.IsActive)
		s.Equal(area.Name, updated.Name)
		s.True(s.client.DiningTable.GetX(s.T().Context(), table.ID).IsActive)
	})

	s.Run("EmptyName_BadRequest", func() {
		w := s.request(restaurant.OwnerID, http.MethodPatch, areaURL(area.ID), `{"name": ""}`)
		s.Equal(http.StatusBadRequest, w.Code, w.Body.String())
	})

	s.Run("OtherOwner_NotFoundAndUnchanged", func() {
		w := s.request(s.setupRestaurant().OwnerID, http.MethodPatch, areaURL(area.ID), `{"name": "Hijacked"}`)
		s.Equal(http.StatusNotFound, w.Code)
		s.Equal(area.Name, s.client.Area.GetX(s.T().Context(), area.ID).Name)
	})
}

func (s *AreaTestSuite) TestDeleteArea() {
	restaurant := s.setupRestaurant()
	area := s.setupArea(restaurant)
	table := s.setupTable(area)
	deleteAs := func(ownerID uuid.UUID) int {
		return s.request(ownerID, http.MethodDelete, areaURL(area.ID), nil).Code
	}

	s.Equal(http.StatusNotFound, deleteAs(s.setupRestaurant().OwnerID))

	s.Equal(http.StatusConflict, deleteAs(restaurant.OwnerID))
	s.Equal(http.StatusOK, s.request(restaurant.OwnerID, http.MethodGet, areaURL(area.ID), nil).Code, "still there after a 409")

	s.Require().NoError(table.Update().SetDeletedAt(table.CreateTime).Exec(s.T().Context()))
	s.Equal(http.StatusNoContent, deleteAs(restaurant.OwnerID), "deleted tables don't count")

	s.Equal(http.StatusNotFound, deleteAs(restaurant.OwnerID))
	s.Equal(http.StatusNotFound, s.request(restaurant.OwnerID, http.MethodGet, areaURL(area.ID), nil).Code)
	s.Equal(http.StatusNotFound, s.request(restaurant.OwnerID, http.MethodPatch, areaURL(area.ID), `{"name": "Back"}`).Code)
	w := s.request(restaurant.OwnerID, http.MethodGet, areaAPIBase+"?restaurant_id="+restaurant.ID.String(), nil)
	s.Empty(decodeData[[]dto.Area](s, w))
}
