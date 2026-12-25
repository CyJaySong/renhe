package rdb

import (
	"context"
	"database/sql"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/schema"
)

// masterCtxKey 用于在 context 中标记强制走主库读的键。
type masterCtxKey struct{}

// WithMaster 将强制走主库读的标记注入 context，后续通过该 ctx 的读操作在非事务环境下路由到主库；
// 若 ctx 中已存在事务，仍优先路由到事务，避免绕过事务快照或引发自锁。
func WithMaster(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, masterCtxKey{}, true)
}

// WithoutMaster 清除 context 中的强制主库读标记，在非事务环境下恢复默认从库读路由（事务中仍优先走事务）。
func WithoutMaster(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, masterCtxKey{}, false)
}

// MasterFromContext 判断 context 是否标记了强制走主库读。
func MasterFromContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(masterCtxKey{}).(bool)
	return v
}

// Writer 返回写操作目标：事务中返回事务，否则返回主库。
func (d *DB) Writer(ctx context.Context) bun.IDB {
	if tx, ok := TxFromContext(ctx); ok {
		return tx
	}
	return d.master
}

// Reader 返回读操作目标：事务中返回事务，标记 WithMaster 时返回主库，否则返回从库。
func (d *DB) Reader(ctx context.Context) bun.IDB {
	if tx, ok := TxFromContext(ctx); ok {
		return tx
	}
	if MasterFromContext(ctx) {
		return d.master
	}
	return d.Slave()
}

// --- Read operations → Reader (tx > WithMaster > slave) ---

// NewSelect 创建 SELECT 查询，按 事务 > WithMaster > 从库 自动路由。
func (d *DB) NewSelect(ctx context.Context) *bun.SelectQuery {
	return d.Reader(ctx).NewSelect()
}

// QueryContext 执行原生查询，按 事务 > WithMaster > 从库 自动路由。
func (d *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.Reader(ctx).QueryContext(ctx, query, args...)
}

// QueryRowContext 执行原生单行查询，按 事务 > WithMaster > 从库 自动路由。
func (d *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return d.Reader(ctx).QueryRowContext(ctx, query, args...)
}

// --- Write operations → Writer (master, tx fallback) ---

// NewInsert 创建 INSERT 查询，自动路由到主库或事务。
func (d *DB) NewInsert(ctx context.Context) *bun.InsertQuery {
	return d.Writer(ctx).NewInsert()
}

// NewUpdate 创建 UPDATE 查询，自动路由到主库或事务。
func (d *DB) NewUpdate(ctx context.Context) *bun.UpdateQuery {
	return d.Writer(ctx).NewUpdate()
}

// NewDelete 创建 DELETE 查询，自动路由到主库或事务。
func (d *DB) NewDelete(ctx context.Context) *bun.DeleteQuery {
	return d.Writer(ctx).NewDelete()
}

// NewMerge 创建 MERGE 查询，自动路由到主库或事务。
func (d *DB) NewMerge(ctx context.Context) *bun.MergeQuery {
	return d.Writer(ctx).NewMerge()
}

// NewRaw 创建原生 SQL 查询，自动路由到主库或事务。
func (d *DB) NewRaw(ctx context.Context, query string, args ...any) *bun.RawQuery {
	return d.Writer(ctx).NewRaw(query, args...)
}

// ExecContext 执行原生写操作，自动路由到主库或事务。
func (d *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.Writer(ctx).ExecContext(ctx, query, args...)
}

// --- DDL operations → always master ---

// Dialect 返回主库的 SQL 方言。
func (d *DB) Dialect() schema.Dialect {
	return d.master.Dialect()
}

// NewValues 创建 VALUES 子查询，始终使用主库。
func (d *DB) NewValues(model any) *bun.ValuesQuery {
	return d.master.NewValues(model)
}

// NewCreateTable 创建建表查询，始终路由到主库。
func (d *DB) NewCreateTable(ctx context.Context) *bun.CreateTableQuery {
	return d.Writer(ctx).NewCreateTable()
}

// NewDropTable 创建删表查询，始终路由到主库。
func (d *DB) NewDropTable(ctx context.Context) *bun.DropTableQuery {
	return d.Writer(ctx).NewDropTable()
}

// NewCreateIndex 创建索引查询，始终路由到主库。
func (d *DB) NewCreateIndex(ctx context.Context) *bun.CreateIndexQuery {
	return d.Writer(ctx).NewCreateIndex()
}

// NewDropIndex 创建删索引查询，始终路由到主库。
func (d *DB) NewDropIndex(ctx context.Context) *bun.DropIndexQuery {
	return d.Writer(ctx).NewDropIndex()
}

// NewTruncateTable 创建清空表查询，始终路由到主库。
func (d *DB) NewTruncateTable(ctx context.Context) *bun.TruncateTableQuery {
	return d.Writer(ctx).NewTruncateTable()
}

// NewAddColumn 创建加列查询，始终路由到主库。
func (d *DB) NewAddColumn(ctx context.Context) *bun.AddColumnQuery {
	return d.Writer(ctx).NewAddColumn()
}

// NewDropColumn 创建删列查询，始终路由到主库。
func (d *DB) NewDropColumn(ctx context.Context) *bun.DropColumnQuery {
	return d.Writer(ctx).NewDropColumn()
}
