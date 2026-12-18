package rdb

import (
	"strings"
	"testing"
	"time"

	"github.com/cyjaysong/renhe/os/rcfg"
	"github.com/spf13/viper"
)

func TestSlowQueryThreshold(t *testing.T) {
	if (Config{}).slowQueryThreshold() != defaultSlowQueryThreshold {
		t.Fatal("default")
	}
	if (Config{SlowQueryThreshold: 2 * time.Second}).slowQueryThreshold() != 2*time.Second {
		t.Fatal("custom")
	}
	if (Config{SlowQueryThreshold: -1}).slowQueryThreshold() != 0 {
		t.Fatal("negative")
	}
}

func TestHealthAndPingTimeouts(t *testing.T) {
	if (Config{}).healthCheckInterval() != defaultHealthCheckInterval {
		t.Fatal("health default")
	}
	if (Config{}).pingTimeout() != defaultPingTimeout {
		t.Fatal("ping default")
	}
	if (Config{HealthCheckInterval: time.Second}).healthCheckInterval() != time.Second {
		t.Fatal("health custom")
	}
	if (Config{PingTimeout: 2 * time.Second}).pingTimeout() != 2*time.Second {
		t.Fatal("ping custom")
	}
}

func TestConfigUnmarshalTimezone(t *testing.T) {
	v := viper.New()
	v.SetConfigType("yaml")
	err := v.ReadConfig(strings.NewReader(`
database:
  default:
    dsn: "postgres://u:p@127.0.0.1:5432/db?sslmode=disable"
    timezone: "Asia/Shanghai"
    slave:
      - "postgres://u:p@127.0.0.1:5433/db?sslmode=disable"
`))
	if err != nil {
		t.Fatalf("read yaml: %v", err)
	}
	var cfg Config
	if err := v.Sub("database.default").Unmarshal(&cfg, rcfg.YamlTagOption); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cfg.Timezone != "Asia/Shanghai" {
		t.Fatalf("Timezone=%q, want Asia/Shanghai", cfg.Timezone)
	}
	if len(cfg.SlaveDSN) != 1 {
		t.Fatalf("SlaveDSN len=%d, want 1", len(cfg.SlaveDSN))
	}
}
