package rdb

import (
	"context"
	"testing"

	"github.com/uptrace/bun"
)

func TestMasterContextHelpers(t *testing.T) {
	if MasterFromContext(nil) {
		t.Fatal("nil context should not force master")
	}
	base := context.Background()
	if MasterFromContext(base) {
		t.Fatal("default context should not force master")
	}
	if !MasterFromContext(WithMaster(nil)) {
		t.Fatal("WithMaster(nil) should force master")
	}
	masterCtx := WithMaster(base)
	if !MasterFromContext(masterCtx) {
		t.Fatal("WithMaster should force master")
	}
	if MasterFromContext(WithoutMaster(masterCtx)) {
		t.Fatal("WithoutMaster should clear master flag")
	}
	if MasterFromContext(WithoutMaster(nil)) {
		t.Fatal("WithoutMaster(nil) should not force master")
	}
}

func TestReaderAndWriterRouting(t *testing.T) {
	masterDB := new(bun.DB)
	slaveDB := new(bun.DB)
	slave := &slaveNode{db: slaveDB}
	slave.healthy.Store(true)

	db := &DB{
		master: masterDB,
		slaves: []*slaveNode{slave},
	}

	var tx bun.Tx
	base := context.Background()

	// 默认上下文与 nil 上下文：读走从库，写走主库
	if got := db.Reader(base); got != slaveDB {
		t.Fatalf("Reader(base) = %p, want slave %p", got, slaveDB)
	}
	if got := db.Reader(nil); got != slaveDB {
		t.Fatalf("Reader(nil) = %p, want slave %p", got, slaveDB)
	}
	if got := db.Writer(base); got != masterDB {
		t.Fatalf("Writer(base) = %p, want master %p", got, masterDB)
	}
	if got := db.Writer(nil); got != masterDB {
		t.Fatalf("Writer(nil) = %p, want master %p", got, masterDB)
	}

	// WithMaster / WithoutMaster 切换主从读
	masterCtx := WithMaster(base)
	if got := db.Reader(masterCtx); got != masterDB {
		t.Fatalf("Reader(WithMaster) = %p, want master %p", got, masterDB)
	}
	if got := db.Reader(WithoutMaster(masterCtx)); got != slaveDB {
		t.Fatalf("Reader(WithoutMaster(WithMaster)) = %p, want slave %p", got, slaveDB)
	}

	// 事务优先级最高：无论 WithMaster / WithoutMaster 在事务内外均优先返回 tx
	txCtx := WithTx(base, tx)
	for name, ctx := range map[string]context.Context{
		"WithTx":                      txCtx,
		"WithMaster(WithTx)":          WithMaster(txCtx),
		"WithTx(WithMaster)":          WithTx(masterCtx, tx),
		"WithoutMaster(WithTx)":       WithoutMaster(txCtx),
		"WithoutMaster(WithMasterTx)": WithoutMaster(WithMaster(txCtx)),
	} {
		if got, ok := db.Reader(ctx).(bun.Tx); !ok || got != tx {
			t.Fatalf("Reader(%s) = %T, want bun.Tx", name, db.Reader(ctx))
		}
		if got, ok := db.Writer(ctx).(bun.Tx); !ok || got != tx {
			t.Fatalf("Writer(%s) = %T, want bun.Tx", name, db.Writer(ctx))
		}
	}
}
