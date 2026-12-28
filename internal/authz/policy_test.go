package authz

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/Jiruu246/rms/internal/apperr"
)

func TestAuthorize(t *testing.T) {
	ownerID := uuid.New()
	owned := Resource{RestaurantID: uuid.New(), OwnerUserID: ownerID}

	tests := map[string]struct {
		actor    Actor
		resource Resource
		expected error
	}{
		"Owner":                      {Actor{UserID: ownerID}, owned, nil},
		"Admin":                      {Actor{UserID: uuid.New(), Role: RoleAdmin}, owned, nil},
		"Stranger":                   {Actor{UserID: uuid.New()}, owned, apperr.ErrForbidden},
		"NoUserIDAndNoResourceOwner": {Actor{}, Resource{}, apperr.ErrForbidden},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.ErrorIs(t, Authorize(tt.actor, tt.resource), tt.expected)
		})
	}
}
