package dto

import (
	"github.com/google/uuid"
)

type CreateModifierRequest struct {
	Name         string                `json:"name" validate:"required,min=1,max=255"`
	MinSelect    int                   `json:"min_select" validate:"min=0" default:"0"`
	MaxSelect    *int                  `json:"max_select" validate:"omitempty,min=1" default:"1"`
	RestaurantID uuid.UUID             `json:"restaurant_id" validate:"required"`
	Options      []ModifierOptionInput `json:"options" validate:"dive"` // saved in this order
}

type UpdateModifierRequest struct {
	Name      *string               `json:"name" validate:"omitempty,min=1,max=255"`
	MinSelect *int                  `json:"min_select" validate:"omitempty,min=0"`
	MaxSelect *int                  `json:"max_select" validate:"omitempty,min=1"`
	Options   []ModifierOptionInput `json:"options" validate:"dive"` // saved in this order
}

type Modifier struct {
	ID           uuid.UUID        `json:"id"`
	Name         string           `json:"name"`
	MinSelect    int              `json:"min_select"`
	MaxSelect    int              `json:"max_select"`
	RestaurantID uuid.UUID        `json:"restaurant_id"`
	Options      []ModifierOption `json:"options,omitzero"`
}
