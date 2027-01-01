package integration_tests

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

const tableAPIBase = "/api/tables"

type TableTestSuite struct {
	IntegrationTestSuite
}

func TestTableTestSuite(t *testing.T) {
	suite.Run(t, new(TableTestSuite))
}

func tableURL(id uuid.UUID) string {
	return tableAPIBase + "/" + id.String()
}

func (s *TableTestSuite) TestCreateTable() {
	restaurant := s.setupRestaurant()
	area := s.setupArea(restaurant)
	create := func(ownerID uuid.UUID, body string) (int, dto.Table) {
		w := s.request(ownerID, http.MethodPost, tableAPIBase, body)
		return w.Code, decodeData[dto.Table](s, w)
	}

	s.Run("Defaults", func() {
		code, table := create(restaurant.OwnerID, fmt.Sprintf(`{"name": "T1", "area_id": %q}`, area.ID))
		s.Equal(http.StatusCreated, code)
		s.NotEqual(uuid.Nil, table.ID)
		s.Equal(dto.Table{ID: table.ID, Name: "T1", IsActive: true, AreaID: area.ID}, table)
	})

	s.Run("AllFieldsAndDuplicateName", func() {
		code, table := create(restaurant.OwnerID, fmt.Sprintf(`{"name": "T1", "capacity": 6, "display_order": 2, "is_active": false, "area_id": %q}`, area.ID))
		s.Equal(http.StatusCreated, code)
		capacity := 6
		s.Equal(dto.Table{ID: table.ID, Name: "T1", Capacity: &capacity, DisplayOrder: 2, AreaID: area.ID}, table)
	})

	for name, body := range map[string]string{
		"MissingName":  fmt.Sprintf(`{"area_id": %q}`, area.ID),
		"MissingArea":  `{"name": "T1"}`,
		"ZeroCapacity": fmt.Sprintf(`{"name": "T1", "capacity": 0, "area_id": %q}`, area.ID),
	} {
		s.Run(name+"_BadRequest", func() {
			code, _ := create(restaurant.OwnerID, body)
			s.Equal(http.StatusBadRequest, code)
		})
	}

	s.Run("OtherOwner_NotFound", func() {
		code, _ := create(s.setupRestaurant().OwnerID, fmt.Sprintf(`{"name": "T1", "area_id": %q}`, area.ID))
		s.Equal(http.StatusNotFound, code)
	})

	s.Run("DeletedArea_NotFound", func() {
		deleted := s.setupArea(restaurant)
		s.Require().NoError(deleted.Update().SetDeletedAt(time.Now()).Exec(s.T().Context()))
		code, _ := create(restaurant.OwnerID, fmt.Sprintf(`{"name": "T1", "area_id": %q}`, deleted.ID))
		s.Equal(http.StatusNotFound, code)
	})
}

func (s *TableTestSuite) TestGetTable() {
	restaurant := s.setupRestaurant()
	table := s.setupTable(s.setupArea(restaurant))

	w := s.request(restaurant.OwnerID, http.MethodGet, tableURL(table.ID), nil)
	s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	s.Equal(table.ID, decodeData[dto.Table](s, w).ID)

	s.Equal(http.StatusNotFound, s.request(s.setupRestaurant().OwnerID, http.MethodGet, tableURL(table.ID), nil).Code)
	s.Equal(http.StatusNotFound, s.request(restaurant.OwnerID, http.MethodGet, tableURL(uuid.New()), nil).Code)
	s.Equal(http.StatusBadRequest, s.request(restaurant.OwnerID, http.MethodGet, tableAPIBase+"/invalid-id", nil).Code)
}

func (s *TableTestSuite) TestListTables() {
	ctx := s.T().Context()
	restaurant := s.setupRestaurant()
	patio, indoor := s.setupArea(restaurant), s.setupArea(restaurant)
	t10 := s.setupTable(patio).Update().SetName("T10").SetDisplayOrder(2).SaveX(ctx)
	t2 := s.setupTable(patio).Update().SetName("T2").SetDisplayOrder(1).SaveX(ctx)
	bar := s.setupTable(indoor).Update().SetName("Bar").SetDisplayOrder(3).SaveX(ctx)
	other := s.setupRestaurant()
	otherArea := s.setupArea(other)
	s.setupTable(otherArea)

	listURL := tableAPIBase + "?restaurant_id=" + restaurant.ID.String()
	list := func(url string) []uuid.UUID {
		w := s.request(restaurant.OwnerID, http.MethodGet, url, nil)
		s.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		ids := []uuid.UUID{}
		for _, table := range decodeData[[]dto.Table](s, w) {
			ids = append(ids, table.ID)
		}
		return ids
	}

	s.Equal([]uuid.UUID{t2.ID, t10.ID, bar.ID}, list(listURL))
	s.Equal([]uuid.UUID{t2.ID, t10.ID}, list(listURL+"&area_id="+patio.ID.String()))
	s.Empty(list(listURL+"&area_id="+otherArea.ID.String()), "another restaurant's area")

	s.Equal(http.StatusNotFound, s.request(other.OwnerID, http.MethodGet, listURL, nil).Code)
	s.Equal(http.StatusBadRequest, s.request(restaurant.OwnerID, http.MethodGet, tableAPIBase, nil).Code)
	s.Equal(http.StatusBadRequest, s.request(restaurant.OwnerID, http.MethodGet, listURL+"&area_id=nope", nil).Code)
}

func (s *TableTestSuite) TestUpdateTable() {
	restaurant := s.setupRestaurant()
	area := s.setupArea(restaurant)
	table := s.setupTable(area)
	update := func(ownerID uuid.UUID, body string) (int, dto.Table) {
		w := s.request(ownerID, http.MethodPatch, tableURL(table.ID), body)
		return w.Code, decodeData[dto.Table](s, w)
	}

	s.Run("PartialKeepsCapacity", func() {
		code, updated := update(restaurant.OwnerID, `{"name": "Window"}`)
		s.Equal(http.StatusOK, code)
		s.Equal("Window", updated.Name)
		s.Equal(table.Capacity, updated.Capacity)
		s.Equal(area.ID, updated.AreaID)
	})

	s.Run("Capacity", func() {
		code, updated := update(restaurant.OwnerID, `{"capacity": 8}`)
		s.Equal(http.StatusOK, code)
		s.Require().NotNil(updated.Capacity)
		s.Equal(8, *updated.Capacity)

		code, _ = update(restaurant.OwnerID, `{"capacity": 0}`)
		s.Equal(http.StatusBadRequest, code)

		code, updated = update(restaurant.OwnerID, `{"capacity": null}`)
		s.Equal(http.StatusOK, code)
		s.Nil(updated.Capacity)
	})

	s.Run("EmptyName_BadRequest", func() {
		code, _ := update(restaurant.OwnerID, `{"name": ""}`)
		s.Equal(http.StatusBadRequest, code)
	})

	s.Run("OtherOwner_NotFound", func() {
		code, _ := update(s.setupRestaurant().OwnerID, `{"name": "Hijacked"}`)
		s.Equal(http.StatusNotFound, code)
	})

	s.Run("MoveWithinRestaurant", func() {
		target := s.setupArea(restaurant)
		code, updated := update(restaurant.OwnerID, fmt.Sprintf(`{"area_id": %q}`, target.ID))
		s.Equal(http.StatusOK, code)
		s.Equal(target.ID, updated.AreaID)
	})

	s.Run("CannotMoveToAnotherRestaurant", func() {
		// Same owner, so only the restaurant check can stop it.
		second := s.setupRestaurant().Update().SetOwnerID(restaurant.OwnerID).SaveX(s.T().Context())
		before := s.client.DiningTable.GetX(s.T().Context(), table.ID).AreaID
		code, _ := update(restaurant.OwnerID, fmt.Sprintf(`{"area_id": %q}`, s.setupArea(second).ID))
		s.Equal(http.StatusNotFound, code)
		s.Equal(before, s.client.DiningTable.GetX(s.T().Context(), table.ID).AreaID)
	})
}

func (s *TableTestSuite) TestDeleteTable() {
	restaurant := s.setupRestaurant()
	table := s.setupTable(s.setupArea(restaurant))
	deleteAs := func(ownerID uuid.UUID) int {
		return s.request(ownerID, http.MethodDelete, tableURL(table.ID), nil).Code
	}

	s.Equal(http.StatusNotFound, deleteAs(s.setupRestaurant().OwnerID))
	s.Equal(http.StatusNoContent, deleteAs(restaurant.OwnerID))

	s.Equal(http.StatusNotFound, deleteAs(restaurant.OwnerID))
	s.Equal(http.StatusNotFound, s.request(restaurant.OwnerID, http.MethodGet, tableURL(table.ID), nil).Code)
	s.Equal(http.StatusNotFound, s.request(restaurant.OwnerID, http.MethodPatch, tableURL(table.ID), `{"name": "Back"}`).Code)
	w := s.request(restaurant.OwnerID, http.MethodGet, tableAPIBase+"?restaurant_id="+restaurant.ID.String(), nil)
	s.Empty(decodeData[[]dto.Table](s, w))
}

func (s *TableTestSuite) TestDeleteArea_WaitsForTableBeingAdded() {
	restaurant := s.setupRestaurant()
	area := s.setupArea(restaurant)
	areaRepo := repos.NewEntAreaRepository(s.client)
	tableRepo := repos.NewEntTableRepository(s.client)
	deleted := make(chan int, 1)

	err := repos.NewEntTransactor(s.client).WithinTx(s.T().Context(), func(ctx context.Context) error {
		if err := areaRepo.LockForNewTable(ctx, restaurant.ID, area.ID); err != nil {
			return err
		}
		go func() {
			deleted <- s.request(restaurant.OwnerID, http.MethodDelete, areaURL(area.ID), nil).Code
		}()
		select {
		case code := <-deleted:
			return fmt.Errorf("delete didn't wait for the table: got %d", code)
		case <-time.After(300 * time.Millisecond):
		}
		_, err := tableRepo.Create(ctx, &dto.CreateTableRequest{Name: "T1", AreaID: area.ID})
		return err
	})
	s.Require().NoError(err)
	s.Equal(http.StatusConflict, <-deleted)
}
