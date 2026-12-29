package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"entgo.io/ent/schema/mixin"
	"github.com/google/uuid"
)

type MenuItem struct {
	ent.Schema
}

func (MenuItem) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixin.UpdateTime{},
		mixin.CreateTime{},
	}
}

func (MenuItem) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).
			Immutable(),
		field.String("name").
			NotEmpty().
			MaxLen(255).
			Comment("Menu item name"),
		field.String("description").
			Default("").
			MaxLen(1000).
			Comment("Menu item description"),
		field.Float("price").
			Min(0).
			Comment("Menu item price"),
		field.UUID("image_media_asset_id", uuid.UUID{}).
			Optional().
			Nillable().
			Comment("MediaAsset backing this menu item's image"),
		field.Bool("is_available").
			Default(true).
			Comment("Whether the menu item is available"),
		field.UUID("restaurant_id", uuid.UUID{}).
			Comment("ID of the restaurant this menu item belongs to"),
		field.UUID("category_id", uuid.UUID{}).
			Optional().
			Comment("ID of the category this menu item belongs to"),
		field.Time("deleted_at").
			Optional().
			Nillable().
			Comment("When the menu item was deleted; null while it is on the menu"),
	}
}

func (MenuItem) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("restaurant_id", "create_time", "id").
			Annotations(
				entsql.DescColumns("create_time"),
				entsql.IndexWhere("deleted_at IS NULL"),
			),
	}
}

func (MenuItem) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("restaurant", Restaurant.Type).
			Ref("menu_items").
			Unique().
			Required().
			Field("restaurant_id"),
		edge.From("category", Category.Type).
			Ref("menu_items").
			Unique().
			Field("category_id"),
		edge.To("modifiers", Modifier.Type),
		edge.To("order_items", OrderItem.Type),
		edge.To("image_asset", MediaAsset.Type).
			Field("image_media_asset_id").
			Unique(),
	}
}
