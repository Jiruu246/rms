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

type ModifierOption struct {
	ent.Schema
}

func (ModifierOption) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixin.UpdateTime{},
	}
}

func (ModifierOption) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).
			Immutable(),
		field.String("name").
			NotEmpty().
			MaxLen(255).
			Comment("Modifier option name"),
		field.Float("price").
			Default(0.0).
			Comment("Price of the modifier option"),
		field.Bool("available").
			Default(true).
			Comment("Whether the modifier option is available"),
		field.Bool("pre_select").
			Default(false).
			Comment("Whether the modifier option is pre-selected"),
		field.Int("max_quantity").
			Default(1).
			Min(1).
			Comment("How many of this option can be ordered per item, e.g. 2 for up to two extra eggs"),
		field.Int("position").
			Default(0).
			Comment("Place in the modifier's list of options, starting at 0"),
		field.UUID("modifier_id", uuid.UUID{}).
			Comment("ID of the modifier this option belongs to"),
		field.Time("deleted_at").
			Optional().
			Nillable().
			Comment("When the modifier option was deleted; null while it is in use"),
	}
}

func (ModifierOption) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("modifier_id").
			Annotations(entsql.IndexWhere("deleted_at IS NULL")),
	}
}

func (ModifierOption) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Checks(map[string]string{
			"modifier_options_max_quantity": "max_quantity >= 1",
		}),
	}
}

func (ModifierOption) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("modifier", Modifier.Type).
			Ref("modifier_options").
			Unique().
			Required().
			Field("modifier_id"),
		edge.To("order_item_modifier_options", OrderItemModifierOption.Type),
	}
}
