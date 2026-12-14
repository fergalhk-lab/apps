package config

import (
	"time"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	S3Bucket     string        `envconfig:"S3_BUCKET"      required:"true"`
	JWTSecret    string        `envconfig:"JWT_SECRET"     required:"true"`
	Port         string        `envconfig:"PORT"           default:"8080"`
	SecureCookie bool          `envconfig:"SECURE_COOKIE"  default:"true"`
	AuthExpiry   time.Duration `envconfig:"AUTH_EXPIRY"    default:"24h"`
	// GoogleClientID is enforced by the server's main, not here, so the seed
	// and fxrates-sync commands can load the config without it.
	GoogleClientID string `envconfig:"GOOGLE_CLIENT_ID"`
}

func Load() (Config, error) {
	var c Config
	if err := envconfig.Process("", &c); err != nil {
		return Config{}, err
	}
	return c, nil
}
