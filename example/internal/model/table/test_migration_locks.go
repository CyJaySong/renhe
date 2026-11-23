// ==========================================================================
// Code generated and maintained by RenHe CLI tool. DO NOT EDIT.
// ==========================================================================

package table

import (
	"example/internal/model/ent"
	"example/internal/model/table/internal"
)

var TestMigrationLocks = &testMigrationLocksTable{}

// testMigrationLocksTable is the metadata for table test_migration_locks.
type testMigrationLocksTable struct{}

func (*testMigrationLocksTable) Model() *ent.TestMigrationLocks {
	return (*ent.TestMigrationLocks)(nil)
}

func (*testMigrationLocksTable) Table() string {
	return internal.TestMigrationLocksTable
}

func (*testMigrationLocksTable) Columns() internal.TestMigrationLocksColumns {
	return internal.TestMigrationLocksColumnsVar
}

func (*testMigrationLocksTable) Idents() internal.TestMigrationLocksIdents {
	return internal.TestMigrationLocksIdentsVar
}
