// Package config загружает и проверяет конфигурацию сервиса
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

var (
	ErrReadConfig       = errors.New("read config")
	ErrLogLevelRequired = errors.New("log level required")
	ErrHostRequired     = errors.New("host required")
	ErrInvalidPort      = errors.New("invalid port")
	ErrDBFieldRequired  = errors.New("database setting required")
	ErrInvalidLimit     = errors.New("limit must be positive")
	ErrInvalidDuration  = errors.New("duration must be positive")
)

// envBindings связывает ключи конфига с переменными окружения из .env / docker-compose.
var envBindings = []struct{ key, env string }{
	{"database.host", "POSTGRES_HOST"},
	{"database.port", "POSTGRES_PORT"},
	{"database.name", "POSTGRES_DB"},
	{"database.user", "POSTGRES_USER"},
	{"database.password", "POSTGRES_PASSWORD"},
}

type Config struct {
	Logger    LoggerConf
	GRPC      ServerConf
	Database  DatabaseConf
	RateLimit RateLimitConf
}

type LoggerConf struct {
	Level  string
	Output string
}

type ServerConf struct {
	Host string
	Port int
}

type DatabaseConf struct {
	Host     string
	Port     int
	Name     string
	User     string
	Password string
	SSLMode  string
}

type RateLimitConf struct {
	Login           int
	Password        int
	IP              int
	Interval        time.Duration
	CleanupInterval time.Duration
}

func New(path string) (Config, error) {
	v := viper.New()
	v.SetConfigFile(path)

	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	for _, b := range envBindings {
		_ = v.BindEnv(b.key, b.env)
	}

	if err := v.ReadInConfig(); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrReadConfig, err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if err := c.Logger.validate(); err != nil {
		return err
	}
	if err := c.GRPC.validate("grpc"); err != nil {
		return err
	}
	if err := c.Database.validate(); err != nil {
		return err
	}
	return c.RateLimit.validate()
}

func (c LoggerConf) validate() error {
	if c.Level == "" {
		return ErrLogLevelRequired
	}
	return nil
}

func (c ServerConf) validate(name string) error {
	if c.Host == "" {
		return fmt.Errorf("%s server: %w", name, ErrHostRequired)
	}
	if !validPort(c.Port) {
		return fmt.Errorf("%s server: %w", name, ErrInvalidPort)
	}
	return nil
}

func (c ServerConf) Address() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func (c DatabaseConf) validate() error {
	fields := []struct{ name, value string }{
		{"host", c.Host},
		{"name", c.Name},
		{"user", c.User},
		{"password", c.Password},
		{"sslMode", c.SSLMode},
	}
	for _, f := range fields {
		if f.value == "" {
			return fmt.Errorf("%w: %s", ErrDBFieldRequired, f.name)
		}
	}
	if !validPort(c.Port) {
		return fmt.Errorf("database: %w", ErrInvalidPort)
	}
	return nil
}

func (c DatabaseConf) DSN() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.User, c.Password),
		Host:     net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
		Path:     c.Name,
		RawQuery: "sslmode=" + url.QueryEscape(c.SSLMode),
	}
	return u.String()
}

func (c RateLimitConf) validate() error {
	limits := []struct {
		name  string
		value int
	}{
		{"login", c.Login},
		{"password", c.Password},
		{"ip", c.IP},
	}
	for _, l := range limits {
		if l.value <= 0 {
			return fmt.Errorf("rateLimit.%s: %w", l.name, ErrInvalidLimit)
		}
	}

	durations := []struct {
		name  string
		value time.Duration
	}{
		{"interval", c.Interval},
		{"cleanupInterval", c.CleanupInterval},
	}
	for _, d := range durations {
		if d.value <= 0 {
			return fmt.Errorf("rateLimit.%s: %w", d.name, ErrInvalidDuration)
		}
	}
	return nil
}

func validPort(port int) bool {
	return port > 0 && port <= 65535
}
