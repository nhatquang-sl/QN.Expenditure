package config

import (
	"os"

	sharedconfig "qn.expenditure/shared/config"
)

const defaultPort = 8080

// JwtConfig holds the settings the .NET WebAPI signs access tokens with. The
// key names match the shared appsettings.json "Jwt" section.
type JwtConfig struct {
	Issuer               string
	Audience             string
	AccessTokenSecretKey string
}

type AppConfig struct {
	Application struct {
		Version string
	}
	ConnectionStrings struct {
		PGTradingApi string
	}
	Jwt        JwtConfig
	TradingApi struct {
		Port int
	}
}

// LoadJSONConfig reads appsettings.json (CONFIG_PATH overrides the path) and
// applies environment overrides.
func LoadJSONConfig() AppConfig {
	path := os.Getenv("CONFIG_PATH")
	if path == "" {
		path = "credentials/appsettings.json"
	}

	return sharedconfig.LoadJSON(path, func(cfg *AppConfig) {
		if v := os.Getenv("VERSION"); v != "" {
			cfg.Application.Version = v
		}
		if v := os.Getenv("PG_TRADING_API_CONNECTION"); v != "" {
			cfg.ConnectionStrings.PGTradingApi = v
		}
		if cfg.TradingApi.Port == 0 {
			cfg.TradingApi.Port = defaultPort
		}
	})
}
