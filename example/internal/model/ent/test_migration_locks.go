// ==========================================================================
// Code generated and maintained by RenHe CLI tool. DO NOT EDIT.
// ==========================================================================

package ent

import (
	"github.com/uptrace/bun"
)

// TestMigrationLocks is the entity for table test_migration_locks.
type TestMigrationLocks struct {
	bun.BaseModel `bun:"table:test_migration_locks"`
	Id            int64  `bun:"id,pk,autoincrement"`
	TableName     string `bun:"table_name,type:varchar"`
}
