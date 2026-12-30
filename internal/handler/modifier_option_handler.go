package handler

import (
	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// CreateModifierOption handles POST /api/modifiers/{id}/options
//
//	@Summary		Create a modifier option
//	@Tags			modifiers
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string							true	"Modifier ID"	format(uuid)
//	@Param			request	body		dto.CreateModifierOptionRequest	true	"Modifier option details"
//	@Success		201		{object}	utils.APIResponse[dto.ModifierOption]
//	@Failure		400		{object}	utils.APIResponse[any]
//	@Failure		404		{object}	utils.APIResponse[any]
//	@Failure		500		{object}	utils.APIResponse[any]
//	@Router			/modifiers/{id}/options [post]
func (h *ModifierHandler) CreateModifierOption(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid modifier ID format")
		return
	}
	var req dto.CreateModifierOptionRequest
	if err := utils.ParseAndValidateRequest(c, &req); err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}
	created, err := h.service.CreateOption(c.Request.Context(), authz.NewActorFromClaims(claims), id, &req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to create modifier option")
		return
	}
	utils.WriteCreated(c.Writer, created)
}

// UpdateModifierOption handles PATCH /api/modifiers/{id}/options/{option_id}
//
//	@Summary		Update a modifier option
//	@Tags			modifiers
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id			path		string							true	"Modifier ID"			format(uuid)
//	@Param			option_id	path		string							true	"Modifier option ID"	format(uuid)
//	@Param			request		body		dto.UpdateModifierOptionRequest	true	"Fields to update"
//	@Success		200			{object}	utils.APIResponse[dto.ModifierOption]
//	@Failure		400			{object}	utils.APIResponse[any]
//	@Failure		404			{object}	utils.APIResponse[any]
//	@Failure		500			{object}	utils.APIResponse[any]
//	@Router			/modifiers/{id}/options/{option_id} [patch]
func (h *ModifierHandler) UpdateModifierOption(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid modifier ID format")
		return
	}
	optionID, err := uuid.Parse(c.Param("option_id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid modifier option ID format")
		return
	}
	var req dto.UpdateModifierOptionRequest
	if err := utils.ParseAndValidateRequest(c, &req); err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}
	updated, err := h.service.UpdateOption(c.Request.Context(), authz.NewActorFromClaims(claims), id, optionID, &req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to update modifier option")
		return
	}
	utils.WriteSuccess(c.Writer, updated)
}

// DeleteModifierOption handles DELETE /api/modifiers/{id}/options/{option_id}
//
//	@Summary		Delete a modifier option
//	@Tags			modifiers
//	@Security		BearerAuth
//	@Param			id			path	string	true	"Modifier ID"			format(uuid)
//	@Param			option_id	path	string	true	"Modifier option ID"	format(uuid)
//	@Success		204	"No Content"
//	@Failure		400	{object}	utils.APIResponse[any]
//	@Failure		404	{object}	utils.APIResponse[any]
//	@Failure		500	{object}	utils.APIResponse[any]
//	@Router			/modifiers/{id}/options/{option_id} [delete]
func (h *ModifierHandler) DeleteModifierOption(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid modifier ID format")
		return
	}
	optionID, err := uuid.Parse(c.Param("option_id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid modifier option ID format")
		return
	}
	if err := h.service.DeleteOption(c.Request.Context(), authz.NewActorFromClaims(claims), id, optionID); err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to delete modifier option")
		return
	}
	utils.WriteNoContent(c.Writer)
}
