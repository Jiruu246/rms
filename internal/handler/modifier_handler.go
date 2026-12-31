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

type ModifierHandler struct {
	service services.ModifierService
}

func NewModifierHandler(service services.ModifierService) *ModifierHandler {
	return &ModifierHandler{
		service: service,
	}
}

// CreateModifier handles POST /api/modifiers
//
//	@Summary		Create a modifier with its options
//	@Tags			modifiers
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.CreateModifierRequest	true	"Modifier details"
//	@Success		201		{object}	utils.APIResponse[dto.Modifier]
//	@Failure		400		{object}	utils.APIResponse[any]
//	@Failure		404		{object}	utils.APIResponse[any]
//	@Failure		500		{object}	utils.APIResponse[any]
//	@Router			/modifiers [post]
func (h *ModifierHandler) CreateModifier(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	var req dto.CreateModifierRequest
	if err := utils.ParseAndValidateRequest(c, &req); err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}
	created, err := h.service.Create(c.Request.Context(), authz.NewActorFromClaims(claims), &req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to create modifier")
		return
	}
	utils.WriteCreated(c.Writer, created)
}

// GetModifier handles GET /api/modifiers/{id}
//
//	@Summary		Get a modifier by ID
//	@Tags			modifiers
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Modifier ID"	format(uuid)
//	@Success		200	{object}	utils.APIResponse[dto.Modifier]
//	@Failure		400	{object}	utils.APIResponse[any]
//	@Failure		404	{object}	utils.APIResponse[any]
//	@Router			/modifiers/{id} [get]
func (h *ModifierHandler) GetModifier(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid modifier ID format")
		return
	}
	modifier, err := h.service.GetByID(c.Request.Context(), authz.NewActorFromClaims(claims), id)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to retrieve modifier")
		return
	}
	utils.WriteSuccess(c.Writer, modifier)
}

// GetAllModifiers handles GET /api/modifiers
//
//	@Summary		List modifiers
//	@Tags			modifiers
//	@Produce		json
//	@Security		BearerAuth
//	@Param			restaurant_id	query		string	true	"Restaurant ID"	format(uuid)
//	@Success		200	{object}	utils.APIResponse[[]dto.Modifier]
//	@Failure		400	{object}	utils.APIResponse[any]
//	@Failure		404	{object}	utils.APIResponse[any]
//	@Failure		500	{object}	utils.APIResponse[any]
//	@Router			/modifiers [get]
func (h *ModifierHandler) GetAllModifiers(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	restaurantID, err := uuid.Parse(c.Query("restaurant_id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid restaurant ID format")
		return
	}

	modifiers, err := h.service.List(c.Request.Context(), authz.NewActorFromClaims(claims), restaurantID)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to get modifiers")
		return
	}
	utils.WriteSuccess(c.Writer, modifiers)
}

// UpdateModifier handles PATCH /api/modifiers/{id}
//
//	@Summary		Update a modifier and its options
//	@Description	`options` is the full list: ones without an `id` are created and ones missing from it are deleted. Leave it out to keep them as they are.
//	@Tags			modifiers
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Modifier ID"	format(uuid)
//	@Param			request	body		dto.UpdateModifierRequest	true	"Fields to update"
//	@Success		200		{object}	utils.APIResponse[dto.Modifier]
//	@Failure		400		{object}	utils.APIResponse[any]
//	@Failure		404		{object}	utils.APIResponse[any]
//	@Failure		500		{object}	utils.APIResponse[any]
//	@Router			/modifiers/{id} [patch]
func (h *ModifierHandler) UpdateModifier(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid modifier ID format")
		return
	}
	var req dto.UpdateModifierRequest
	if err := utils.ParseAndValidateRequest(c, &req); err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}
	updated, err := h.service.Update(c.Request.Context(), authz.NewActorFromClaims(claims), id, &req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to update modifier")
		return
	}
	utils.WriteSuccess(c.Writer, updated)
}

// DeleteModifier handles DELETE /api/modifiers/{id}
//
//	@Summary		Delete a modifier
//	@Tags			modifiers
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Modifier ID"	format(uuid)
//	@Success		204	"No Content"
//	@Failure		400	{object}	utils.APIResponse[any]
//	@Failure		404	{object}	utils.APIResponse[any]
//	@Failure		500	{object}	utils.APIResponse[any]
//	@Router			/modifiers/{id} [delete]
func (h *ModifierHandler) DeleteModifier(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid modifier ID format")
		return
	}
	if err := h.service.Delete(c.Request.Context(), authz.NewActorFromClaims(claims), id); err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to delete modifier")
		return
	}
	utils.WriteNoContent(c.Writer)
}
