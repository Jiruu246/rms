package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"entgo.io/ent/schema/mixin"
	"github.com/google/uuid"
)

type Modifier struct {
	ent.Schema
}

func (Modifier) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixin.UpdateTime{},
	}
}

func (Modifier) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).
			Immutable(),
		field.String("name").
			NotEmpty().
			MaxLen(255).
			Comment("Modifier name"),
		field.Int("min_select").
			Default(0).
			Min(0).
			Comment("How many different options must be chosen; 0 makes the modifier optional"),
		field.Int("max_select").
			Default(1).
			Min(1).
			Comment("How many different options can be chosen"),
		field.UUID("restaurant_id", uuid.UUID{}).
			Comment("ID of the restaurant this modifier belongs to"),
		field.Time("deleted_at").
			Optional().
			Nillable().
			Comment("When the modifier was deleted; null while it is in use"),
	}
}

func (Modifier) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("restaurant_id").
			Annotations(entsql.IndexWhere("deleted_at IS NULL")),
	}
}

func (Modifier) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Checks(map[string]string{
			"modifiers_min_select": "min_select >= 0",
			"modifiers_max_select": "max_select >= 1 AND max_select >= min_select",
		}),
	}
}

func (Modifier) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("restaurant", Restaurant.Type).
			Ref("modifiers").
			Unique().
			Required().
			Field("restaurant_id"),
		edge.To("modifier_options", ModifierOption.Type),
		edge.From("menu_items", MenuItem.Type).
			Ref("modifiers"),
	}
}
