// ==========================================================================
// Code generated and maintained by RenHe CLI tool. DO NOT EDIT.
// ==========================================================================

package ent

import (
	"time"

	"github.com/uptrace/bun"
)

// TestMigrations is the entity for table test_migrations.
type TestMigrations struct {
	bun.BaseModel `bun:"table:test_migrations"`
	Id            int64     `bun:"id,pk,autoincrement"`
	Name          string    `bun:"name,type:varchar"`
	GroupId       *int64    `bun:"group_id,type:bigint"`
	MigratedAt    time.Time `bun:"migrated_at,type:timestamptz,notnull,nullzero,default:CURRENT_TIMESTAMP"`
}
