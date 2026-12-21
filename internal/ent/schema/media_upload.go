package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"entgo.io/ent/schema/mixin"
	"github.com/google/uuid"
)

type MediaUpload struct {
	ent.Schema
}

func (MediaUpload) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixin.UpdateTime{},
		mixin.CreateTime{},
	}
}

func (MediaUpload) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).
			Immutable(),
		field.UUID("owner_id", uuid.UUID{}).
			Immutable().
			Comment("User who requested this upload session; only this user may consume it"),
		field.Enum("purpose").
			Values("menu_item_image", "restaurant_logo", "restaurant_cover_image").
			Immutable().
			Comment("What the resulting asset will be used for"),
		field.String("object_key").
			NotEmpty().
			MaxLen(1024).
			Immutable().
			Unique().
			Comment("Provider-neutral storage object key granted for this session"),
		field.String("final_key").
			NotEmpty().
			MaxLen(1024).
			Immutable().
			Unique().
			Comment("Key the object is copied to on consume. Fixed up front so a retried consume overwrites the same object, and an unconsumed row always records where a stray copy could be"),
		field.Time("expires_at").
			Immutable().
			Comment("Grant deadline; consuming after this time is rejected"),
	}
}

func (MediaUpload) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("owner", User.Type).
			Ref("media_uploads").
			Unique().
			Required().
			Immutable().
			Field("owner_id"),
	}
}

// A row only exists while its upload is pending: consuming it deletes the row
// (see MediaUploadRepository.Consume), so there is no status column. Any row
// past expires_at is an abandoned upload; the expires_at index supports a
// future sweep that deletes them (not implemented yet, see documentation).
func (MediaUpload) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("owner_id"),
		index.Fields("expires_at"),
	}
}
