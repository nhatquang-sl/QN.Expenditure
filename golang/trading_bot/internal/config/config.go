package config

import (
	"os"

	riskevaluate "trading_bot/internal/application/risk/evaluate"
	"trading_bot/internal/indicator"
	"trading_bot/internal/services/kucoin"

	sharedconfig "qn.expenditure/shared/config"
)

type AppConfig struct {
	Application struct {
		Version string
	}
	ConnectionStrings struct {
		PGTrading string
	}
	KuCoin     kucoin.Config `json:"KuCoinConfig"`
	RiskLimits riskevaluate.RiskLimits
	TradingBot struct {
		// BootstrapUserId, when set, gets a trading account on startup if it has
		// none, seeded from Symbols × Timeframes, RiskLimits and
		// PaperStartingCashUsdt. These are seed values only: once the account
		// exists its settings live in the database.
		BootstrapUserId       string
		Symbols               []string
		Timeframes            []string
		PaperStartingCashUsdt float64
		// CredentialsKey (base64, 32 bytes) encrypts users' exchange credentials;
		// set it with TRADING_CREDENTIALS_KEY, never in a committed file.
		// CredentialsKeyVersion is stored with every sealed value (default 1).
		CredentialsKey        string
		CredentialsKeyVersion int
		PollIntervalSeconds   int
		// CandidateMaxAgeMinutes bounds how old a candidate without a decision
		// may be for the retry sweep to still evaluate it.
		CandidateMaxAgeMinutes int
		Indicator              struct {
			RSIPeriod      int
			BBPeriod       int
			BBMultiplier   float64
			RSISlopePeriod int
			Divergence     struct {
				PeakThreshold   float64
				TroughThreshold float64
				LookbackCandles int
			}
		}
	}
}

func LoadJSONConfig() AppConfig {
	path := os.Getenv("CONFIG_PATH")
	if path == "" {
		path = "credentials/appsettings.json"
	}

	return sharedconfig.LoadJSON(path, func(cfg *AppConfig) {
		if v := os.Getenv("VERSION"); v != "" {
			cfg.Application.Version = v
		}
		if v := os.Getenv("PG_TRADING_CONNECTION"); v != "" {
			cfg.ConnectionStrings.PGTrading = v
		}
		if v := os.Getenv("TRADING_CREDENTIALS_KEY"); v != "" {
			cfg.TradingBot.CredentialsKey = v
		}
		if cfg.TradingBot.CredentialsKeyVersion == 0 {
			cfg.TradingBot.CredentialsKeyVersion = 1
		}
		if len(cfg.TradingBot.Symbols) == 0 {
			cfg.TradingBot.Symbols = []string{"BTCUSDT"}
		}
		if len(cfg.TradingBot.Timeframes) == 0 {
			cfg.TradingBot.Timeframes = []string{"15min", "30min", "1hour", "4hour"}
		}
		if cfg.TradingBot.PollIntervalSeconds == 0 {
			cfg.TradingBot.PollIntervalSeconds = 300
		}
		if cfg.TradingBot.Indicator.RSIPeriod == 0 {
			cfg.TradingBot.Indicator.RSIPeriod = 14
		}
		if cfg.TradingBot.Indicator.BBPeriod == 0 {
			cfg.TradingBot.Indicator.BBPeriod = 20
		}
		if cfg.TradingBot.Indicator.BBMultiplier == 0 {
			cfg.TradingBot.Indicator.BBMultiplier = 2.0
		}
		if cfg.TradingBot.Indicator.RSISlopePeriod == 0 {
			cfg.TradingBot.Indicator.RSISlopePeriod = 1
		}
		if cfg.TradingBot.Indicator.Divergence.PeakThreshold == 0 {
			cfg.TradingBot.Indicator.Divergence.PeakThreshold = 68.0
		}
		if cfg.TradingBot.Indicator.Divergence.TroughThreshold == 0 {
			cfg.TradingBot.Indicator.Divergence.TroughThreshold = 32.0
		}
		if cfg.TradingBot.Indicator.Divergence.LookbackCandles == 0 {
			cfg.TradingBot.Indicator.Divergence.LookbackCandles = 20
		}
		defaults := riskevaluate.DefaultLimits()
		if cfg.RiskLimits.MaxDailyLossUsdt == 0 {
			cfg.RiskLimits.MaxDailyLossUsdt = defaults.MaxDailyLossUsdt
		}
		if cfg.RiskLimits.MaxPortfolioExposureUsdt == 0 {
			cfg.RiskLimits.MaxPortfolioExposureUsdt = defaults.MaxPortfolioExposureUsdt
		}
		if cfg.RiskLimits.MaxSymbolExposureUsdt == 0 {
			cfg.RiskLimits.MaxSymbolExposureUsdt = defaults.MaxSymbolExposureUsdt
		}
		if cfg.RiskLimits.MaxOpenPositions == 0 {
			cfg.RiskLimits.MaxOpenPositions = defaults.MaxOpenPositions
		}
		if cfg.RiskLimits.MaxConsecutiveLosses == 0 {
			cfg.RiskLimits.MaxConsecutiveLosses = defaults.MaxConsecutiveLosses
		}
		if cfg.RiskLimits.MinOrderSizeUsdt == 0 {
			cfg.RiskLimits.MinOrderSizeUsdt = defaults.MinOrderSizeUsdt
		}
		if cfg.RiskLimits.OrderSizeUsdt == 0 {
			cfg.RiskLimits.OrderSizeUsdt = defaults.OrderSizeUsdt
		}
		if cfg.TradingBot.PaperStartingCashUsdt == 0 {
			cfg.TradingBot.PaperStartingCashUsdt = 10_000
		}
		if cfg.TradingBot.CandidateMaxAgeMinutes == 0 {
			cfg.TradingBot.CandidateMaxAgeMinutes = 15
		}
	})
}

func (c AppConfig) IndicatorConfig() indicator.Config {
	ind := c.TradingBot.Indicator
	return indicator.Config{
		RSIPeriod:      ind.RSIPeriod,
		BBPeriod:       ind.BBPeriod,
		BBMultiplier:   ind.BBMultiplier,
		RSISlopePeriod: ind.RSISlopePeriod,
		Divergence: indicator.DivergenceConfig{
			PeakThreshold:   ind.Divergence.PeakThreshold,
			TroughThreshold: ind.Divergence.TroughThreshold,
			LookbackCandles: ind.Divergence.LookbackCandles,
		},
	}
}
