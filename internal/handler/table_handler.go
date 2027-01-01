package handler

import (
	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/services"
	"github.com/Jiruu246/rms/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type TableHandler struct {
	service services.TableService
}

func NewTableHandler(service services.TableService) *TableHandler {
	return &TableHandler{service: service}
}

// CreateTable handles POST /api/tables
//
//	@Summary		Create a table
//	@Tags			tables
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.CreateTableRequest	true	"Table details"
//	@Success		201		{object}	utils.APIResponse[dto.Table]
//	@Failure		400		{object}	utils.APIResponse[any]
//	@Failure		404		{object}	utils.APIResponse[any]
//	@Failure		500		{object}	utils.APIResponse[any]
//	@Router			/tables [post]
func (h *TableHandler) CreateTable(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	var req dto.CreateTableRequest
	if err := utils.ParseAndValidateRequest(c, &req); err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}
	created, err := h.service.Create(c.Request.Context(), authz.NewActorFromClaims(claims), &req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to create table")
		return
	}
	utils.WriteCreated(c.Writer, created)
}

// GetTables handles GET /api/tables
//
//	@Summary		List a restaurant's tables
//	@Description	Returns every table, sorted by display_order, then name. Pass area_id to get one area's tables.
//	@Tags			tables
//	@Produce		json
//	@Security		BearerAuth
//	@Param			restaurant_id	query		string	true	"Restaurant ID"	format(uuid)
//	@Param			area_id			query		string	false	"Area ID"		format(uuid)
//	@Success		200				{object}	utils.APIResponse[[]dto.Table]
//	@Failure		400				{object}	utils.APIResponse[any]
//	@Failure		404				{object}	utils.APIResponse[any]
//	@Failure		500				{object}	utils.APIResponse[any]
//	@Router			/tables [get]
func (h *TableHandler) GetTables(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	restaurantID, err := uuid.Parse(c.Query("restaurant_id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid restaurant ID format")
		return
	}
	var areaID *uuid.UUID
	if raw := c.Query("area_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			utils.WriteBadRequest(c.Writer, "Invalid area ID format")
			return
		}
		areaID = &id
	}
	tables, err := h.service.List(c.Request.Context(), authz.NewActorFromClaims(claims), restaurantID, areaID)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to get tables")
		return
	}
	utils.WriteSuccess(c.Writer, tables)
}

// GetTable handles GET /api/tables/{id}
//
//	@Summary		Get a table by ID
//	@Tags			tables
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Table ID"	format(uuid)
//	@Success		200	{object}	utils.APIResponse[dto.Table]
//	@Failure		400	{object}	utils.APIResponse[any]
//	@Failure		404	{object}	utils.APIResponse[any]
//	@Failure		500	{object}	utils.APIResponse[any]
//	@Router			/tables/{id} [get]
func (h *TableHandler) GetTable(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid table ID format")
		return
	}
	table, err := h.service.GetByID(c.Request.Context(), authz.NewActorFromClaims(claims), id)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to retrieve table")
		return
	}
	utils.WriteSuccess(c.Writer, table)
}

// UpdateTable handles PATCH /api/tables/{id}
//
//	@Summary		Update a table
//	@Description	Send area_id to move the table to another area of the same restaurant, or a null capacity to clear it.
//	@Tags			tables
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Table ID"	format(uuid)
//	@Param			request	body		dto.UpdateTableRequest	true	"Fields to update"
//	@Success		200		{object}	utils.APIResponse[dto.Table]
//	@Failure		400		{object}	utils.APIResponse[any]
//	@Failure		404		{object}	utils.APIResponse[any]
//	@Failure		500		{object}	utils.APIResponse[any]
//	@Router			/tables/{id} [patch]
func (h *TableHandler) UpdateTable(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid table ID format")
		return
	}
	var req dto.UpdateTableRequest
	if err := utils.ParseAndValidateRequest(c, &req); err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}
	updated, err := h.service.Update(c.Request.Context(), authz.NewActorFromClaims(claims), id, &req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to update table")
		return
	}
	utils.WriteSuccess(c.Writer, updated)
}

// DeleteTable handles DELETE /api/tables/{id}
//
//	@Summary		Delete a table
//	@Tags			tables
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Table ID"	format(uuid)
//	@Success		204	"No Content"
//	@Failure		400	{object}	utils.APIResponse[any]
//	@Failure		404	{object}	utils.APIResponse[any]
//	@Failure		500	{object}	utils.APIResponse[any]
//	@Router			/tables/{id} [delete]
func (h *TableHandler) DeleteTable(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid table ID format")
		return
	}
	if err := h.service.Delete(c.Request.Context(), authz.NewActorFromClaims(claims), id); err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to delete table")
		return
	}
	utils.WriteNoContent(c.Writer)
}
