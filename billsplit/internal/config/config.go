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
	// DedupLookback is how long an expense blocks an identical one; zero or
	// less disables the check.
	DedupLookback time.Duration `envconfig:"DEDUP_LOOKBACK" default:"1h"`
	// GoogleClientID is enforced by the server's main, not here, so the seed
	// and fxrates-sync commands can load the config without it.
	GoogleClientID string `envconfig:"GOOGLE_CLIENT_ID"`
	// An empty DeepSeekAPIKey disables expense image inference.
	DeepSeekAPIKey  string `envconfig:"DEEPSEEK_API_KEY"`
	DeepSeekModel   string `envconfig:"DEEPSEEK_MODEL"    default:"deepseek-flash"`
	DeepSeekBaseURL string `envconfig:"DEEPSEEK_BASE_URL" default:"https://api.deepseek.com"`
}

func Load() (Config, error) {
	var c Config
	if err := envconfig.Process("", &c); err != nil {
		return Config{}, err
	}
	return c, nil
}
