package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// GroupPoolRef holds the schema definition for user-group -> pool-group references.
type GroupPoolRef struct {
	ent.Schema
}

func (GroupPoolRef) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "group_pool_refs"},
	}
}

func (GroupPoolRef) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("group_id"),
		field.Int64("pool_group_id"),
		field.Int("sort_order").
			Default(0),
		field.Time("created_at").
			Immutable().
			Default(time.Now).
			SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
	}
}

func (GroupPoolRef) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("group", Group.Type).
			Unique().
			Required().
			Field("group_id"),
		edge.To("pool_group", Group.Type).
			Unique().
			Required().
			Field("pool_group_id"),
	}
}

func (GroupPoolRef) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("group_id", "pool_group_id").Unique(),
		index.Fields("group_id", "sort_order"),
		index.Fields("pool_group_id"),
	}
}
