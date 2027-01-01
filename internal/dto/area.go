package dto

import (
	"github.com/google/uuid"
)

type CreateAreaRequest struct {
	Name         string    `json:"name" validate:"required,min=1,max=255"`
	DisplayOrder int       `json:"display_order" validate:"min=0" default:"0"`
	IsActive     *bool     `json:"is_active" default:"true"`
	RestaurantID uuid.UUID `json:"restaurant_id" validate:"required"`
}

type UpdateAreaRequest struct {
	Name         *string `json:"name" validate:"omitempty,min=1,max=255"`
	DisplayOrder *int    `json:"display_order" validate:"omitempty,min=0"`
	IsActive     *bool   `json:"is_active"`
}

type Area struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	DisplayOrder int       `json:"display_order"`
	IsActive     bool      `json:"is_active"`
	RestaurantID uuid.UUID `json:"restaurant_id"`
}
