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

type AreaHandler struct {
	service services.AreaService
}

func NewAreaHandler(service services.AreaService) *AreaHandler {
	return &AreaHandler{service: service}
}

// CreateArea handles POST /api/areas
//
//	@Summary		Create an area
//	@Tags			areas
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.CreateAreaRequest	true	"Area details"
//	@Success		201		{object}	utils.APIResponse[dto.Area]
//	@Failure		400		{object}	utils.APIResponse[any]
//	@Failure		404		{object}	utils.APIResponse[any]
//	@Failure		500		{object}	utils.APIResponse[any]
//	@Router			/areas [post]
func (h *AreaHandler) CreateArea(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	var req dto.CreateAreaRequest
	if err := utils.ParseAndValidateRequest(c, &req); err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}
	created, err := h.service.Create(c.Request.Context(), authz.NewActorFromClaims(claims), &req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to create area")
		return
	}
	utils.WriteCreated(c.Writer, created)
}

// GetAreas handles GET /api/areas
//
//	@Summary		List a restaurant's areas
//	@Description	Returns every area, sorted by display_order, then name.
//	@Tags			areas
//	@Produce		json
//	@Security		BearerAuth
//	@Param			restaurant_id	query		string	true	"Restaurant ID"	format(uuid)
//	@Success		200				{object}	utils.APIResponse[[]dto.Area]
//	@Failure		400				{object}	utils.APIResponse[any]
//	@Failure		404				{object}	utils.APIResponse[any]
//	@Failure		500				{object}	utils.APIResponse[any]
//	@Router			/areas [get]
func (h *AreaHandler) GetAreas(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	restaurantID, err := uuid.Parse(c.Query("restaurant_id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid restaurant ID format")
		return
	}
	areas, err := h.service.List(c.Request.Context(), authz.NewActorFromClaims(claims), restaurantID)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to get areas")
		return
	}
	utils.WriteSuccess(c.Writer, areas)
}

// GetArea handles GET /api/areas/{id}
//
//	@Summary		Get an area by ID
//	@Tags			areas
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Area ID"	format(uuid)
//	@Success		200	{object}	utils.APIResponse[dto.Area]
//	@Failure		400	{object}	utils.APIResponse[any]
//	@Failure		404	{object}	utils.APIResponse[any]
//	@Failure		500	{object}	utils.APIResponse[any]
//	@Router			/areas/{id} [get]
func (h *AreaHandler) GetArea(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid area ID format")
		return
	}
	area, err := h.service.GetByID(c.Request.Context(), authz.NewActorFromClaims(claims), id)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to retrieve area")
		return
	}
	utils.WriteSuccess(c.Writer, area)
}

// UpdateArea handles PATCH /api/areas/{id}
//
//	@Summary		Update an area
//	@Description	Turning an area off leaves its tables' own is_active unchanged.
//	@Tags			areas
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Area ID"	format(uuid)
//	@Param			request	body		dto.UpdateAreaRequest	true	"Fields to update"
//	@Success		200		{object}	utils.APIResponse[dto.Area]
//	@Failure		400		{object}	utils.APIResponse[any]
//	@Failure		404		{object}	utils.APIResponse[any]
//	@Failure		500		{object}	utils.APIResponse[any]
//	@Router			/areas/{id} [patch]
func (h *AreaHandler) UpdateArea(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid area ID format")
		return
	}
	var req dto.UpdateAreaRequest
	if err := utils.ParseAndValidateRequest(c, &req); err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}
	updated, err := h.service.Update(c.Request.Context(), authz.NewActorFromClaims(claims), id, &req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to update area")
		return
	}
	utils.WriteSuccess(c.Writer, updated)
}

// DeleteArea handles DELETE /api/areas/{id}
//
//	@Summary		Delete an area
//	@Description	Fails with 409 while the area still has tables.
//	@Tags			areas
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Area ID"	format(uuid)
//	@Success		204	"No Content"
//	@Failure		400	{object}	utils.APIResponse[any]
//	@Failure		404	{object}	utils.APIResponse[any]
//	@Failure		409	{object}	utils.APIResponse[any]
//	@Failure		500	{object}	utils.APIResponse[any]
//	@Router			/areas/{id} [delete]
func (h *AreaHandler) DeleteArea(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid area ID format")
		return
	}
	if err := h.service.Delete(c.Request.Context(), authz.NewActorFromClaims(claims), id); err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to delete area")
		return
	}
	utils.WriteNoContent(c.Writer)
}
