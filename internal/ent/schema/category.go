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

type Category struct {
	ent.Schema
}

func (Category) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixin.UpdateTime{},
		mixin.CreateTime{},
	}
}

func (Category) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).
			Immutable(),
		field.String("name").
			NotEmpty().
			MaxLen(255).
			Comment("Category name"),
		field.String("description").
			Default("").
			MaxLen(1000).
			Comment("Category description"),
		field.Int("display_order").
			Default(0).
			Min(0).
			Comment("Display order for sorting"),
		field.Bool("is_active").
			Default(true).
			Comment("Whether the category is active"),
		field.UUID("restaurant_id", uuid.UUID{}).
			Comment("ID of the restaurant this category belongs to"),
	}
}

// Indexes declares composite indexes to support cursor pagination.
// Lists are always filtered by restaurant and default to newest first with id
// ascending as the tie-breaker (internal/repos/category_repo.go), so the index has
// the same columns and directions.
func (Category) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("restaurant_id", "create_time", "id").
			Annotations(entsql.DescColumns("create_time")),
	}
}

func (Category) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("restaurant", Restaurant.Type).
			Ref("categories").
			Unique().
			Required().
			Field("restaurant_id"),
		edge.To("menu_items", MenuItem.Type),
	}
}
