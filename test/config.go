package test

import (
	"fmt"
	"log"
	"net/url"
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	StripeSecret        string `mapstructure:"STRIPE_SECRET"`
	ReturnBaseUrl       string `mapstructure:"RETURN_BASE_URL"`
	AppReturnUrl        string `mapstructure:"APP_RETURN_URL"`
	WebHookSecret       string `mapstructure:"WEBHOOK_SECRET"`
	WebHookUrl          string `mapstructure:"WEBHOOK_URL"`
	TerminalId          string `mapstructure:"TERMINAL_ID"`
	FirebaseDatabaseUrl string `mapstructure:"FIREBASE_DATABASE_URL"`
}

func LoadConfig() (*Config, error) {
	config := Config{}

	viper.SetDefault("STRIPE_SECRET", "not_configured")
	viper.SetDefault("RETURN_BASE_URL", "not_configured")
	viper.SetDefault("APP_RETURN_URL", "")
	viper.SetDefault("WEBHOOK_SECRET", "not_configured")
	viper.SetDefault("WEBHOOK_URL", "not_configured")
	viper.SetDefault("TERMINAL_ID", "not_configured")
	viper.SetDefault("FIREBASE_DATABASE_URL", "not_configured")

	viper.SetConfigType("yaml")
	viper.SetConfigName("config")
	viper.AddConfigPath(".")
	viper.AutomaticEnv()

	err := viper.ReadInConfig()
	if err != nil {
		fmt.Printf("config file not loaded, using environment variables: %s \n", err)
	}

	log.Println(viper.AllKeys())
	err = viper.Unmarshal(&config)
	if err != nil {
		log.Fatalf("unable to decode into struct, %v", err)
	}

	log.Println(config.Summary())
	if err := ValidateAppReturnUrl(config.AppReturnUrl); err != nil {
		return nil, err
	}
	return &config, nil
}

// Summary describes the configuration for the log: the URLs and the
// terminal as they are, the Stripe and webhook secrets only whether
// they are set. Never log the Config itself: it holds the secrets.
func (c *Config) Summary() string {
	return fmt.Sprintf("config: RETURN_BASE_URL=%s APP_RETURN_URL=%s WEBHOOK_URL=%s TERMINAL_ID=%s FIREBASE_DATABASE_URL=%s STRIPE_SECRET=%s WEBHOOK_SECRET=%s",
		c.ReturnBaseUrl, c.AppReturnUrl, c.WebHookUrl, c.TerminalId, c.FirebaseDatabaseUrl,
		setOrNot(c.StripeSecret), setOrNot(c.WebHookSecret))
}

func setOrNot(value string) string {
	if value == "" || value == "not_configured" {
		return "not set"
	}
	return "set"
}

// ArrivalPlaceholder stands for the arrival's key in APP_RETURN_URL.
const ArrivalPlaceholder = "{arrival}"

// ValidateAppReturnUrl checks APP_RETURN_URL, the pilot app's page of an
// arrival that a payment started there returns to (e.g.
// https://app.dev.flightbox.aero/movements/LSZE/{arrival}/landing-fee):
// empty (not configured), or an https URL with {arrival} once in its path
// and without query, fragment or credentials. A set but invalid value is
// an error, so a wrong setting stops the deployment instead of sending
// pilots to a wrong page.
func ValidateAppReturnUrl(value string) error {
	if value == "" {
		return nil
	}
	u, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("APP_RETURN_URL is not a URL: %w", err)
	}
	if u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		strings.HasSuffix(value, "?") || strings.HasSuffix(value, "#") {
		return fmt.Errorf("APP_RETURN_URL must be an https URL without query, fragment or credentials: %q", value)
	}
	if strings.Count(value, ArrivalPlaceholder) != 1 || !strings.Contains(u.Path, ArrivalPlaceholder) {
		return fmt.Errorf("APP_RETURN_URL must have %s once in its path: %q", ArrivalPlaceholder, value)
	}
	return nil
}
