// Package config loads the app configuration once, from BANDWIDTH_*
// environment variables and an optional yaml file, into a validated Config.
// It is the only package that reads viper or the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/spf13/viper"
)

// EnvPrefix is the prefix of every environment variable the app reads.
const EnvPrefix = "BANDWIDTH"

// Config is the whole app configuration.
type Config struct {
	Addr          string `mapstructure:"port"`
	LogLevel      string `mapstructure:"log_level"`
	DBPath        string `mapstructure:"db_path"`
	SecureCookies bool   `mapstructure:"secure_cookies"`
	BaseURL       string `mapstructure:"base_url"`
	SMTPHost      string `mapstructure:"smtp_host"`
	SMTPPort      int    `mapstructure:"smtp_port"`
	SMTPUser      string `mapstructure:"smtp_user"`
	SMTPPass      string `mapstructure:"smtp_pass"`
	SMTPFrom      string `mapstructure:"smtp_from"`
	AdminEmails   string `mapstructure:"admin_emails"`
}

// Load reads the defaults, then bandwidth.yaml in the working directory or
// the file given, then the environment. A missing default file is fine; a
// missing file that was asked for is an error.
func Load(file string) (Config, error) {
	v := viper.New()
	v.SetDefault("port", ":8080")
	v.SetDefault("log_level", "info")
	v.SetDefault("db_path", "data/bandwidth.db")
	v.SetDefault("secure_cookies", false)
	v.SetDefault("base_url", "http://localhost:3000")
	v.SetDefault("smtp_host", "")
	v.SetDefault("smtp_port", 587)
	v.SetDefault("smtp_user", "")
	v.SetDefault("smtp_pass", "")
	v.SetDefault("smtp_from", "")
	v.SetDefault("admin_emails", "")
	v.SetEnvPrefix(EnvPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if file != "" {
		v.SetConfigFile(file)
	} else {
		v.SetConfigName("bandwidth")
		v.SetConfigType("yaml")
		v.AddConfigPath(".")
	}
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if file != "" || !errors.As(err, &notFound) {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate reports the first invalid setting.
func (c Config) Validate() error {
	if c.Addr == "" {
		return errors.New("port is required")
	}
	if c.DBPath == "" {
		return errors.New("db_path is required")
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return fmt.Errorf("log_level %q: want debug, info, warn or error", c.LogLevel)
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("base_url %q: want an absolute http or https URL", c.BaseURL)
	}
	if (c.SMTPHost == "") != (c.SMTPFrom == "") {
		return errors.New("smtp_host and smtp_from must be set together")
	}
	if c.SMTPPort < 1 || c.SMTPPort > 65535 {
		return fmt.Errorf("smtp_port %d: want 1-65535", c.SMTPPort)
	}
	return nil
}

// Level is LogLevel parsed; call Validate first.
func (c Config) Level() slog.Level {
	var level slog.Level
	_ = level.UnmarshalText([]byte(c.LogLevel))
	return level
}

// AdminEmailSet splits the comma-separated AdminEmails into a lowercase,
// trimmed lookup set.
func (c Config) AdminEmailSet() map[string]bool {
	emails := map[string]bool{}
	for e := range strings.SplitSeq(c.AdminEmails, ",") {
		e = strings.ToLower(strings.TrimSpace(e))
		if e != "" {
			emails[e] = true
		}
	}
	return emails
}
