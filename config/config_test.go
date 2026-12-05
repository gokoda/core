package config

import (
	"strings"
	"testing"
	"time"
)

type dbConfig struct {
	DSN string `env:"DATABASE_URL" required:"true"`
}

type testConfig struct {
	Port    int           `env:"PORT" default:"8080"`
	Debug   bool          `env:"DEBUG"`
	Timeout time.Duration `env:"TIMEOUT" default:"5s"`
	Brokers []string      `env:"PULSAR_URLS"`
	DB      dbConfig
}

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestLoadAppliesPrefixDefaultsAndNesting(t *testing.T) {
	var c testConfig
	err := load("PAYRUN", &c, env(map[string]string{
		"PAYRUN_DEBUG":        "true",
		"PAYRUN_PULSAR_URLS":  "pulsar://a:6650, pulsar://b:6650",
		"PAYRUN_DATABASE_URL": "postgres://localhost/payrun",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 8080 || !c.Debug || c.Timeout != 5*time.Second {
		t.Fatalf("unexpected values: %+v", c)
	}
	if len(c.Brokers) != 2 || c.Brokers[1] != "pulsar://b:6650" {
		t.Fatalf("brokers = %v", c.Brokers)
	}
	if c.DB.DSN != "postgres://localhost/payrun" {
		t.Fatalf("nested DSN = %q", c.DB.DSN)
	}
}

func TestLoadReportsAllProblems(t *testing.T) {
	var c testConfig
	err := load("", &c, env(map[string]string{"PORT": "eighty"}))
	if err == nil {
		t.Fatal("want an error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "PORT") || !strings.Contains(msg, "DATABASE_URL is required") {
		t.Fatalf("error should name both problems, got: %s", msg)
	}
}
