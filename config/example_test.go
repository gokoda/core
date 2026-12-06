package config_test

import (
	"fmt"
	"os"
	"time"

	"github.com/gokoda/core/config"
)

type DB struct {
	DSN      string `env:"DSN" required:"true" secret:"true"`
	MaxConns int    `env:"MAX_CONNS" default:"10"`
}

type Config struct {
	Port    int           `env:"PORT" default:"8080"`
	Timeout time.Duration `env:"TIMEOUT" default:"5s"`
	DB      DB            `env:"PG"`
}

func Example() {
	os.Setenv("PAYRUN_PG_DSN", "postgres://payrun:secret@localhost/payrun")
	defer os.Unsetenv("PAYRUN_PG_DSN")

	var cfg Config
	if err := config.Load("PAYRUN", &cfg); err != nil {
		panic(err)
	}

	fmt.Println(cfg.Port, cfg.Timeout, cfg.DB.MaxConns)
	fmt.Println(config.Describe("PAYRUN", &cfg)["PAYRUN_PG_DSN"])
	// Output:
	// 8080 5s 10
	// ****
}
