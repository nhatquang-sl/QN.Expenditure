package kucoin

// Config holds KuCoin API credentials and endpoint. Empty credentials are fine for public
// (unauthenticated) endpoints such as GetClosedCandles. Empty BaseUrl means https://api.kucoin.com.
type Config struct {
	BaseUrl    string `json:"BaseUrl"`
	APIKey     string `json:"ApiKey"`
	APISecret  string `json:"ApiSecret"`
	Passphrase string `json:"ApiPassphrase"`
}
