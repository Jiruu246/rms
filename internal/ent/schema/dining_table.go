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

// DiningTable is a table guests sit at. It isn't called Table because ent's
// generated code already uses that name for database tables.
type DiningTable struct {
	ent.Schema
}

func (DiningTable) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixin.UpdateTime{},
		mixin.CreateTime{},
	}
}

func (DiningTable) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).
			Immutable(),
		field.String("name").
			NotEmpty().
			MaxLen(255).
			Comment("Table name; not unique"),
		field.Int("capacity").
			Optional().
			Nillable().
			Min(1).
			Comment("How many people the table seats; null if not set"),
		field.Int("display_order").
			Default(0).
			Min(0).
			Comment("Display order for sorting"),
		field.Bool("is_active").
			Default(true).
			Comment("Whether the table is in use"),
		field.UUID("area_id", uuid.UUID{}).
			Comment("ID of the area this table belongs to"),
		field.Time("deleted_at").
			Optional().
			Nillable().
			Comment("When the table was deleted; null while it exists"),
	}
}

func (DiningTable) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("area_id").
			Annotations(entsql.IndexWhere("deleted_at IS NULL")),
	}
}

func (DiningTable) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Checks(map[string]string{
			"dining_tables_capacity": "capacity >= 1",
		}),
	}
}

func (DiningTable) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("area", Area.Type).
			Ref("dining_tables").
			Unique().
			Required().
			Field("area_id"),
	}
}
