package config

import (
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

type pgConfig struct {
	DSN      string `env:"DSN" required:"true" secret:"true"`
	MaxConns int32  `env:"MAX_CONNS" default:"10"`
}

type logConfig struct {
	Level string `env:"LOG_LEVEL" default:"info"`
}

type serviceConfig struct {
	Port     int           `env:"PORT" default:"8080"`
	Debug    bool          `env:"DEBUG"`
	Timeout  time.Duration `env:"TIMEOUT" default:"5s"`
	Rate     float64       `env:"RATE"`
	Workers  uint8         `env:"WORKERS"`
	Brokers  []string      `env:"BROKERS"`
	Ports    []int         `env:"PORTS"`
	Level    slog.Level    `env:"LEVEL" default:"WARN"`
	Addr     netip.Addr    `env:"ADDR"`
	Ignored  string        `env:"-"`
	Untagged string
	Log      logConfig
	Postgres pgConfig `env:"PG"`
	Replica  pgConfig `env:"REPLICA"`
	private  string   //nolint:unused
}

func TestLoad(t *testing.T) {
	var c serviceConfig
	err := load("SVC", &c, env(map[string]string{
		"SVC_PORT":              "9090",
		"SVC_DEBUG":             "true",
		"SVC_RATE":              "0.25",
		"SVC_WORKERS":           "4",
		"SVC_BROKERS":           "a:1, b:2,,",
		"SVC_PORTS":             "80,443",
		"SVC_ADDR":              "10.0.0.1",
		"SVC_LOG_LEVEL":         "debug",
		"SVC_PG_DSN":            "postgres://primary",
		"SVC_REPLICA_DSN":       "postgres://replica",
		"SVC_REPLICA_MAX_CONNS": "3",
		"SVC_IGNORED":           "nope",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 9090 || !c.Debug || c.Timeout != 5*time.Second || c.Rate != 0.25 || c.Workers != 4 {
		t.Errorf("scalars = %+v", c)
	}
	if strings.Join(c.Brokers, "|") != "a:1|b:2" || len(c.Ports) != 2 || c.Ports[1] != 443 {
		t.Errorf("slices = %v %v", c.Brokers, c.Ports)
	}
	if c.Level != slog.LevelWarn || c.Addr != netip.MustParseAddr("10.0.0.1") {
		t.Errorf("text unmarshalers = %v %v", c.Level, c.Addr)
	}
	if c.Log.Level != "debug" {
		t.Errorf("untagged nested struct = %+v", c.Log)
	}
	if c.Postgres.DSN != "postgres://primary" || c.Postgres.MaxConns != 10 {
		t.Errorf("Postgres = %+v", c.Postgres)
	}
	if c.Replica.DSN != "postgres://replica" || c.Replica.MaxConns != 3 {
		t.Errorf("Replica = %+v", c.Replica)
	}
	if c.Ignored != "" {
		t.Error(`env:"-" field was loaded`)
	}
}

func TestLoadWithoutPrefix(t *testing.T) {
	var c logConfig
	if err := load("", &c, env(map[string]string{"LOG_LEVEL": "warn"})); err != nil || c.Level != "warn" {
		t.Fatalf("Level = %q, err = %v", c.Level, err)
	}
}

func TestEmptyValueUsesDefault(t *testing.T) {
	var c serviceConfig
	err := load("SVC", &c, env(map[string]string{"SVC_PORT": "", "SVC_PG_DSN": "x", "SVC_REPLICA_DSN": "y"}))
	if err != nil || c.Port != 8080 {
		t.Fatalf("Port = %d, err = %v", c.Port, err)
	}
}

func TestLoadReportsAllProblems(t *testing.T) {
	var c serviceConfig
	err := load("SVC", &c, env(map[string]string{
		"SVC_PORT":   "not-a-number",
		"SVC_PORTS":  "1,x",
		"SVC_ADDR":   "999.1.1.1",
		"SVC_PG_DSN": "ok",
	}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"SVC_PORT:", "SVC_PORTS: item 1", "SVC_ADDR:", "SVC_REPLICA_DSN is required"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestLoadRejectsNonStruct(t *testing.T) {
	var n int
	var nilPtr *serviceConfig
	for _, dst := range []any{n, &n, serviceConfig{}, nilPtr} {
		if err := load("", dst, env(nil)); err == nil {
			t.Errorf("load(%T) succeeded", dst)
		}
	}
}

func TestUnsupportedType(t *testing.T) {
	var c struct {
		M map[string]string `env:"M"`
	}
	if err := load("", &c, env(map[string]string{"M": "a=b"})); err == nil {
		t.Error("expected unsupported type error")
	}
}

func TestMustLoadPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustLoad did not panic")
		}
	}()
	var c struct {
		X string `env:"GOKODA_TEST_SURELY_UNSET_VAR" required:"true"`
	}
	MustLoad("", &c)
}

func TestMustLoadFromProcessEnv(t *testing.T) {
	t.Setenv("GKTEST_PORT", "1234")
	var c struct {
		Port int `env:"PORT"`
	}
	MustLoad("GKTEST", &c)
	if c.Port != 1234 {
		t.Errorf("Port = %d", c.Port)
	}
}

func TestDescribeMasksSecrets(t *testing.T) {
	c := serviceConfig{
		Port:     8080,
		Brokers:  []string{"a", "b"},
		Level:    slog.LevelDebug,
		Postgres: pgConfig{DSN: "postgres://user:pw@db", MaxConns: 5},
	}
	d := Describe("SVC", &c)
	want := map[string]string{
		"SVC_PORT":         "8080",
		"SVC_BROKERS":      "a,b",
		"SVC_LEVEL":        "DEBUG",
		"SVC_PG_DSN":       "****",
		"SVC_PG_MAX_CONNS": "5",
		"SVC_REPLICA_DSN":  "", // empty secrets stay empty, so you can see they're unset
		"SVC_LOG_LEVEL":    "",
	}
	for k, v := range want {
		if d[k] != v {
			t.Errorf("Describe[%s] = %q, want %q", k, d[k], v)
		}
	}
	if _, ok := d["SVC_IGNORED"]; ok {
		t.Error("Describe includes an env:\"-\" field")
	}
	if len(Describe("", 42)) != 0 {
		t.Error("Describe(non-struct) should be empty")
	}
}

func TestPointerFields(t *testing.T) {
	type cfg struct {
		Enabled  *bool          `env:"ENABLED" default:"true"`
		Limit    *int           `env:"LIMIT"`
		Timeout  *time.Duration `env:"TIMEOUT"`
		Disabled *bool          `env:"DISABLED"`
		Addr     *netip.Addr    `env:"ADDR"`
	}
	var c cfg
	if err := load("", &c, env(map[string]string{"LIMIT": "5", "DISABLED": "false", "ADDR": "10.0.0.1"})); err != nil {
		t.Fatal(err)
	}
	if c.Enabled == nil || !*c.Enabled || c.Limit == nil || *c.Limit != 5 || c.Timeout != nil || c.Disabled == nil || *c.Disabled || c.Addr == nil || c.Addr.String() != "10.0.0.1" {
		t.Fatalf("loaded %+v", c)
	}
	if err := load("", &c, env(map[string]string{"ENABLED": "nope"})); err == nil {
		t.Error("a malformed bool must fail")
	}
	d := Describe("", &cfg{Limit: new(int)})
	if d["LIMIT"] != "0" || d["ENABLED"] != "" {
		t.Errorf("Describe = %v", d)
	}
}
