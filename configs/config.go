package configs

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL, Token, Address string
}

func Load() (Config, error) {
	c := Config{DatabaseURL: os.Getenv("DATABASE_URL"), Token: os.Getenv("NOMAD_TOKEN"), Address: os.Getenv("NOMAD_ADDRESS")}
	if c.Address == "" {
		c.Address = "127.0.0.1:8080"
	}
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	if len(c.Token) < 24 {
		return c, fmt.Errorf("NOMAD_TOKEN must contain at least 24 characters")
	}
	return c, nil
}
