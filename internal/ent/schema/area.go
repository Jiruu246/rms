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

// Area is a part of a restaurant that holds tables, e.g. "Patio".
type Area struct {
	ent.Schema
}

func (Area) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixin.UpdateTime{},
		mixin.CreateTime{},
	}
}

func (Area) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).
			Immutable(),
		field.String("name").
			NotEmpty().
			MaxLen(255).
			Comment("Area name; not unique"),
		field.Int("display_order").
			Default(0).
			Min(0).
			Comment("Display order for sorting"),
		field.Bool("is_active").
			Default(true).
			Comment("Whether the area is in use; its tables keep their own is_active"),
		field.UUID("restaurant_id", uuid.UUID{}).
			Comment("ID of the restaurant this area belongs to"),
		field.Time("deleted_at").
			Optional().
			Nillable().
			Comment("When the area was deleted; null while it exists"),
	}
}

func (Area) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("restaurant_id").
			Annotations(entsql.IndexWhere("deleted_at IS NULL")),
	}
}

func (Area) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("restaurant", Restaurant.Type).
			Ref("areas").
			Unique().
			Required().
			Field("restaurant_id"),
		edge.To("dining_tables", DiningTable.Type),
	}
}
