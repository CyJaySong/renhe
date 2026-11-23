// ==========================================================================
// Code generated and maintained by RenHe CLI tool. DO NOT EDIT.
// ==========================================================================

package table

import (
	"example/internal/model/ent"
	"example/internal/model/table/internal"
)

var TestMigrations = &testMigrationsTable{}

// testMigrationsTable is the metadata for table test_migrations.
type testMigrationsTable struct{}

func (*testMigrationsTable) Model() *ent.TestMigrations {
	return (*ent.TestMigrations)(nil)
}

func (*testMigrationsTable) Table() string {
	return internal.TestMigrationsTable
}

func (*testMigrationsTable) Columns() internal.TestMigrationsColumns {
	return internal.TestMigrationsColumnsVar
}

func (*testMigrationsTable) Idents() internal.TestMigrationsIdents {
	return internal.TestMigrationsIdentsVar
}
