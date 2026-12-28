package authz

import "github.com/google/uuid"

// Resource is who owns the thing being accessed. Every entity belongs to a
// restaurant, so OwnerUserID is that restaurant's owner.
type Resource struct {
	RestaurantID uuid.UUID
	OwnerUserID  uuid.UUID
}
