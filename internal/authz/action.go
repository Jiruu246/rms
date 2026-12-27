package authz

// Action is what an Actor wants to do with a Resource.
type Action string

const (
	ActionRead Action = "read"
	// ActionWrite covers create, update and delete.
	ActionWrite Action = "write"
)
