package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/mixin"
	"github.com/google/uuid"
)

type Restaurant struct {
	ent.Schema
}

func (Restaurant) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixin.UpdateTime{},
	}
}

func (Restaurant) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).Unique().
			Immutable(),
		field.String("name").NotEmpty(),
		field.Text("description").Optional(),
		field.String("phone").Optional(),
		field.String("email").Optional(),
		field.String("address").Optional(),
		field.String("city").Optional(),
		field.String("state").Optional(),
		field.String("zip_code").Optional(),
		field.String("country").Optional(),
		field.UUID("logo_media_asset_id", uuid.UUID{}).
			Optional().
			Nillable().
			Comment("MediaAsset backing this restaurant's logo image"),
		field.UUID("cover_image_media_asset_id", uuid.UUID{}).
			Optional().
			Nillable().
			Comment("MediaAsset backing this restaurant's cover image"),
		field.Enum("status").Values("active", "inactive", "closed").Default("active"),
		field.JSON("operating_hours", map[string]any{}).Optional(),
		field.String("currency").Optional(),
		field.UUID("owner_id", uuid.UUID{}),
	}
}

func (Restaurant) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("restaurants").
			Unique().
			Required().
			Field("owner_id"),
		edge.To("menu_items", MenuItem.Type),
		edge.To("categories", Category.Type),
		edge.To("modifiers", Modifier.Type),
		edge.To("orders", Order.Type),
		edge.To("areas", Area.Type),
		edge.To("logo_asset", MediaAsset.Type).
			Field("logo_media_asset_id").
			Unique(),
		edge.To("cover_image_asset", MediaAsset.Type).
			Field("cover_image_media_asset_id").
			Unique(),
	}
}
