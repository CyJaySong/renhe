// ==========================================================================
// Code generated and maintained by RenHe CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import "github.com/uptrace/bun"

const TestMigrationLocksTable = "test_migration_locks"

// TestMigrationLocksColumns defines the column names for table test_migration_locks.
type TestMigrationLocksColumns struct {
	Id        string
	TableName string
}

// TestMigrationLocksIdents defines the column ident for table test_migration_locks.
type TestMigrationLocksIdents struct {
	Id        bun.Ident
	TableName bun.Ident
}

var TestMigrationLocksColumnsVar = TestMigrationLocksColumns{
	Id:        "id",
	TableName: "table_name",
}

var TestMigrationLocksIdentsVar = TestMigrationLocksIdents{
	Id:        bun.Ident("id"),
	TableName: bun.Ident("table_name"),
}
