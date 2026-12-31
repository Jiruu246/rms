package dto

import (
	"github.com/google/uuid"
)

type ModifierOptionInput struct {
	ID          *uuid.UUID `json:"id"` // left out for a new option
	Name        string     `json:"name" validate:"required,min=1,max=255"`
	Price       float64    `json:"price"` // negative for a discount, e.g. "no cheese"
	Available   *bool      `json:"available" default:"true"`
	PreSelect   bool       `json:"pre_select"`
	MaxQuantity *int       `json:"max_quantity" validate:"omitempty,min=1" default:"1"`
}

type ModifierOption struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Price       float64   `json:"price"`
	Available   bool      `json:"available"`
	PreSelect   bool      `json:"pre_select"`
	MaxQuantity int       `json:"max_quantity"`
	ModifierID  uuid.UUID `json:"modifier_id"`
}
