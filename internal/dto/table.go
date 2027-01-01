package dto

import (
	"github.com/google/uuid"
)

type CreateTableRequest struct {
	Name         string    `json:"name" validate:"required,min=1,max=255"`
	Capacity     *int      `json:"capacity" validate:"omitempty,min=1" extensions:"x-nullable"`
	DisplayOrder int       `json:"display_order" validate:"min=0" default:"0"`
	IsActive     *bool     `json:"is_active" default:"true"`
	AreaID       uuid.UUID `json:"area_id" validate:"required"`
}

type UpdateTableRequest struct {
	Name         *string       `json:"name" validate:"omitempty,min=1,max=255"`
	Capacity     Nullable[int] `json:"capacity,omitzero" swaggertype:"integer" extensions:"x-nullable"` // null clears it
	DisplayOrder *int          `json:"display_order" validate:"omitempty,min=0"`
	IsActive     *bool         `json:"is_active"`
	AreaID       *uuid.UUID    `json:"area_id"` // must be in the same restaurant
}

type Table struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Capacity     *int      `json:"capacity" extensions:"x-nullable"`
	DisplayOrder int       `json:"display_order"`
	IsActive     bool      `json:"is_active"`
	AreaID       uuid.UUID `json:"area_id"`
}
