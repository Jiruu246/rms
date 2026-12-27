package dto

import (
	"github.com/google/uuid"
)

// TODO: put rquest struct into Handler layer
type CreateMenuItemRequest struct {
	Name         string    `json:"name" validate:"required"`
	Description  string    `json:"description"`
	Price        float64   `json:"price" validate:"required"`
	IsAvailable  bool      `json:"is_available"`
	RestaurantID uuid.UUID `json:"restaurant_id" validate:"required"`
	CategoryID   uuid.UUID `json:"category_id"`
}

type UpdateMenuItemRequest struct {
	Name        *string    `json:"name"`
	Description *string    `json:"description"`
	Price       *float64   `json:"price"`
	IsAvailable *bool      `json:"is_available"`
	CategoryID  *uuid.UUID `json:"category_id"`
}

type MenuItem struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Description  string     `json:"description"`
	Price        float64    `json:"price"`
	IsAvailable  bool       `json:"is_available"`
	RestaurantID uuid.UUID  `json:"restaurant_id"`
	CategoryID   uuid.UUID  `json:"category_id"`
	Modifiers    []Modifier `json:"modifiers,omitempty"`
}

type MenuItemListItem struct {
	ID          uuid.UUID         `json:"id"`
	Name        string            `json:"name"`
	Price       float64           `json:"price"`
	IsAvailable bool              `json:"is_available"`
	Category    *MenuItemCategory `json:"category" extensions:"x-nullable"`
}

type MenuItemCategory struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}
