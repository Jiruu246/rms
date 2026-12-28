package authz

import (
	"github.com/google/uuid"

	"github.com/Jiruu246/rms/internal/apperr"
)

// RoleAdmin is the platform-wide bypass role, matched against the JWT "role" claim.
const RoleAdmin = "admin"

// Authorize allows admins and the resource's owner, and returns
// apperr.ErrForbidden for everyone else.
func Authorize(actor Actor, resource Resource) error {
	if actor.Role == RoleAdmin {
		return nil
	}
	if resource.OwnerUserID != uuid.Nil && resource.OwnerUserID == actor.UserID {
		return nil
	}
	return apperr.ErrForbidden
}
