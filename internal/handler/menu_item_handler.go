package handler

import (
	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/services"
	"github.com/Jiruu246/rms/pkg/pagination"
	"github.com/Jiruu246/rms/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type MenuItemHandler struct {
	service services.MenuItemService
}

func NewMenuItemHandler(service services.MenuItemService) *MenuItemHandler {
	return &MenuItemHandler{service: service}
}

// CreateMenuItem handles POST /api/menu-items
//
//	@Summary		Create a menu item
//	@Tags			menu-items
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.CreateMenuItemRequest	true	"Menu item details"
//	@Success		201		{object}	utils.APIResponse[dto.MenuItem]
//	@Failure		400		{object}	utils.APIResponse[any]
//	@Failure		404		{object}	utils.APIResponse[any]
//	@Failure		500		{object}	utils.APIResponse[any]
//	@Router			/menu-items [post]
func (h *MenuItemHandler) CreateMenuItem(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	var req dto.CreateMenuItemRequest
	if err := utils.ParseAndValidateRequest(c, &req); err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}
	created, err := h.service.Create(c.Request.Context(), authz.NewActorFromClaims(claims), &req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to create menu item")
		return
	}
	utils.WriteCreated(c.Writer, created)
}

// GetMenuItems handles GET /api/menu-items
//
//	@Summary		List menu items
//	@Description	Cursor-paginated list of menu items for a restaurant the caller owns, newest first by default. Sort format: "field:asc" (supported field: create_time).
//	@Tags			menu-items
//	@Produce		json
//	@Security		BearerAuth
//	@Param			restaurant_id	query		string	true	"Restaurant ID"	format(uuid)
//	@Param			limit			query		int		false	"Page size"		default(20)
//	@Param			cursor			query		string	false	"Opaque pagination cursor"
//	@Param			sort			query		string	false	"Sort spec, e.g. create_time:asc"
//	@Success		200				{object}	utils.APIResponse[pagination.PageResponse[dto.MenuItemListItem]]
//	@Failure		400				{object}	utils.APIResponse[any]
//	@Failure		404				{object}	utils.APIResponse[any]
//	@Failure		500				{object}	utils.APIResponse[any]
//	@Router			/menu-items [get]
func (h *MenuItemHandler) GetMenuItems(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	restaurantID, err := uuid.Parse(c.Query("restaurant_id"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid restaurant ID format")
		return
	}

	req, err := pagination.ParsePageRequest(c.Query("limit"), c.Query("cursor"), c.Query("sort"))
	if err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}

	page, err := h.service.List(c.Request.Context(), authz.NewActorFromClaims(claims), restaurantID, req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to fetch menu items")
		return
	}
	utils.WriteSuccess(c.Writer, page)
}

// GetMenuItem handles GET /api/menu-items/{id}
//
//	@Summary		Get a menu item by ID
//	@Tags			menu-items
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Menu item ID"	format(uuid)
//	@Success		200	{object}	utils.APIResponse[dto.MenuItem]
//	@Failure		400	{object}	utils.APIResponse[any]
//	@Failure		404	{object}	utils.APIResponse[any]
//	@Router			/menu-items/{id} [get]
func (h *MenuItemHandler) GetMenuItem(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid menu item ID format")
		return
	}
	item, err := h.service.GetByID(c.Request.Context(), authz.NewActorFromClaims(claims), id)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to retrieve menu item")
		return
	}
	utils.WriteSuccess(c.Writer, item)
}

// UpdateMenuItem handles PATCH /api/menu-items/{id}
//
//	@Summary		Update a menu item
//	@Tags			menu-items
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string							true	"Menu item ID"	format(uuid)
//	@Param			request	body		dto.UpdateMenuItemRequest	true	"Fields to update"
//	@Success		200		{object}	utils.APIResponse[dto.MenuItem]
//	@Failure		400		{object}	utils.APIResponse[any]
//	@Failure		404		{object}	utils.APIResponse[any]
//	@Failure		500		{object}	utils.APIResponse[any]
//	@Router			/menu-items/{id} [patch]
func (h *MenuItemHandler) UpdateMenuItem(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid menu item ID format")
		return
	}
	var req dto.UpdateMenuItemRequest
	if err := utils.ParseAndValidateRequest(c, &req); err != nil {
		utils.WriteBadRequest(c.Writer, err.Error())
		return
	}
	updated, err := h.service.Update(c.Request.Context(), authz.NewActorFromClaims(claims), id, &req)
	if err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to update menu item")
		return
	}
	utils.WriteSuccess(c.Writer, updated)
}

// DeleteMenuItem handles DELETE /api/menu-items/{id}
//
//	@Summary		Delete a menu item
//	@Tags			menu-items
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Menu item ID"	format(uuid)
//	@Success		204	"No Content"
//	@Failure		400	{object}	utils.APIResponse[any]
//	@Failure		404	{object}	utils.APIResponse[any]
//	@Failure		409	{object}	utils.APIResponse[any]
//	@Failure		500	{object}	utils.APIResponse[any]
//	@Router			/menu-items/{id} [delete]
func (h *MenuItemHandler) DeleteMenuItem(c *gin.Context) {
	claims := c.MustGet("claims").(utils.JWTClaims)

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.WriteBadRequest(c.Writer, "Invalid menu item ID format")
		return
	}
	if err := h.service.Delete(c.Request.Context(), authz.NewActorFromClaims(claims), id); err != nil {
		apperr.WriteHTTPError(c.Writer, err, "Failed to delete menu item")
		return
	}
	utils.WriteNoContent(c.Writer)
}
