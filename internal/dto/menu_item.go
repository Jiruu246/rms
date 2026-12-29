package dto

import (
	"github.com/google/uuid"
)

// TODO: put rquest struct into Handler layer
type CreateMenuItemRequest struct {
	Name         string     `json:"name" validate:"required,min=1,max=255"`
	Description  string     `json:"description" validate:"max=1000"`
	Price        *float64   `json:"price" validate:"required,min=0"`
	IsAvailable  bool       `json:"is_available"`
	RestaurantID uuid.UUID  `json:"restaurant_id" validate:"required"`
	CategoryID   *uuid.UUID `json:"category_id" extensions:"x-nullable"`
}

type UpdateMenuItemRequest struct {
	Name        *string             `json:"name" validate:"omitempty,min=1,max=255"`
	Description *string             `json:"description" validate:"omitempty,max=1000"`
	Price       *float64            `json:"price" validate:"omitempty,min=0"`
	IsAvailable *bool               `json:"is_available"`
	CategoryID  Nullable[uuid.UUID] `json:"category_id,omitzero" swaggertype:"string" format:"uuid" extensions:"x-nullable"`
}

type MenuItemImageSlot string

// A menu item has a single image today; it is still a named slot so it goes
// through the same media flow as every other resource.
const MenuItemImageSlotMain MenuItemImageSlot = "main"

func ParseMenuItemImageSlot(s string) (slot MenuItemImageSlot, ok bool) {
	switch MenuItemImageSlot(s) {
	case MenuItemImageSlotMain:
		return MenuItemImageSlot(s), true
	default:
		return "", false
	}
}

type UpdateMenuItemImageRequest struct {
	UploadID uuid.UUID `json:"upload_id" validate:"required"`
}

type MenuItem struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Description  string     `json:"description"`
	Price        float64    `json:"price"`
	IsAvailable  bool       `json:"is_available"`
	RestaurantID uuid.UUID  `json:"restaurant_id"`
	CategoryID   *uuid.UUID `json:"category_id" extensions:"x-nullable"`
	ImageURL     string     `json:"image_url,omitempty"`
	Modifiers    []Modifier `json:"modifiers,omitempty"`
}

type MenuItemListItem struct {
	ID          uuid.UUID         `json:"id"`
	Name        string            `json:"name"`
	Price       float64           `json:"price"`
	IsAvailable bool              `json:"is_available"`
	ImageURL    string            `json:"image_url,omitempty"`
	Category    *MenuItemCategory `json:"category" extensions:"x-nullable"`
}

type MenuItemCategory struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}
