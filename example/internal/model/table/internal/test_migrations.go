// ==========================================================================
// Code generated and maintained by RenHe CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import "github.com/uptrace/bun"

const TestMigrationsTable = "test_migrations"

// TestMigrationsColumns defines the column names for table test_migrations.
type TestMigrationsColumns struct {
	Id         string
	Name       string
	GroupId    string
	MigratedAt string
}

// TestMigrationsIdents defines the column ident for table test_migrations.
type TestMigrationsIdents struct {
	Id         bun.Ident
	Name       bun.Ident
	GroupId    bun.Ident
	MigratedAt bun.Ident
}

var TestMigrationsColumnsVar = TestMigrationsColumns{
	Id:         "id",
	Name:       "name",
	GroupId:    "group_id",
	MigratedAt: "migrated_at",
}

var TestMigrationsIdentsVar = TestMigrationsIdents{
	Id:         bun.Ident("id"),
	Name:       bun.Ident("name"),
	GroupId:    bun.Ident("group_id"),
	MigratedAt: bun.Ident("migrated_at"),
}
