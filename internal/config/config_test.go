package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	testHost    = "0.0.0.0"
	testDBName  = "antibruteforce"
	testSSLMode = "disable"
	testDBHost  = "localhost"
	testPass    = "secret"
)

const validConfig = `
logger:
  level: "INFO"
  output: ""
grpc:
  host: "0.0.0.0"
  port: 50051
database:
  host: "localhost"
  port: 5432
  name: "antibruteforce"
  user: "antibruteforce"
  sslMode: "disable"
rateLimit:
  login: 10
  password: 100
  ip: 1000
  interval: "1m"
  cleanupInterval: "30s"
`

func writeConfig(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// validCfg — заведомо валидный конфиг для табличных тестов validate.
func validCfg() Config {
	return Config{
		Logger: LoggerConf{Level: "INFO"},
		GRPC:   ServerConf{Host: testHost, Port: 50051},
		Database: DatabaseConf{
			Host: testDBHost, Port: 5432, Name: testDBName, User: "abf", Password: testPass, SSLMode: testSSLMode,
		},
		RateLimit: RateLimitConf{
			Login: 10, Password: 100, IP: 1000, Interval: time.Minute, CleanupInterval: time.Minute,
		},
	}
}

// Тесты с t.Setenv нельзя делать параллельными: окружение общее для всего процесса.

func TestNew(t *testing.T) {
	t.Setenv("POSTGRES_PASSWORD", testPass)

	cfg, err := New(writeConfig(t, validConfig))
	require.NoError(t, err)

	want := Config{
		Logger: LoggerConf{Level: "INFO"},
		GRPC:   ServerConf{Host: testHost, Port: 50051},
		Database: DatabaseConf{
			Host:     testDBHost,
			Port:     5432,
			Name:     testDBName,
			User:     "antibruteforce",
			Password: testPass, // из окружения, в файле его нет
			SSLMode:  testSSLMode,
		},
		RateLimit: RateLimitConf{
			Login:           10,
			Password:        100,
			IP:              1000,
			Interval:        time.Minute,      // "1m" → time.Duration
			CleanupInterval: 30 * time.Second, // camelCase-ключ из YAML совпал с полем
		},
	}
	require.Equal(t, want, cfg)
}

func TestNewEnvOverrides(t *testing.T) {
	t.Setenv("POSTGRES_PASSWORD", testPass)
	t.Setenv("POSTGRES_HOST", "postgres")
	t.Setenv("POSTGRES_PORT", "6543")
	t.Setenv("RATELIMIT_LOGIN", "5")
	t.Setenv("RATELIMIT_INTERVAL", "30s")

	cfg, err := New(writeConfig(t, validConfig))
	require.NoError(t, err)

	require.Equal(t, "postgres", cfg.Database.Host)
	require.Equal(t, 6543, cfg.Database.Port)
	require.Equal(t, 5, cfg.RateLimit.Login)
	require.Equal(t, 30*time.Second, cfg.RateLimit.Interval)

	// Не переопределённые значения остаются из файла.
	require.Equal(t, testDBName, cfg.Database.Name)
	require.Equal(t, 100, cfg.RateLimit.Password)
}

func TestNewRepoConfigIsValid(t *testing.T) {
	// Конфиг из репозитория должен загружаться: так он не разойдётся с кодом незаметно.
	t.Setenv("POSTGRES_PASSWORD", testPass)

	_, err := New(filepath.Join("..", "..", "configs", "config.yaml"))
	require.NoError(t, err)
}

func TestNewErrors(t *testing.T) {
	t.Run("file not found", func(t *testing.T) {
		_, err := New(filepath.Join(t.TempDir(), "missing.yaml"))
		require.ErrorIs(t, err, ErrReadConfig)
		require.ErrorIs(t, err, fs.ErrNotExist)
	})

	t.Run("broken yaml", func(t *testing.T) {
		_, err := New(writeConfig(t, "grpc: [unclosed"))
		require.ErrorIs(t, err, ErrReadConfig)
	})

	t.Run("wrong field type", func(t *testing.T) {
		_, err := New(writeConfig(t, "grpc:\n  port: \"not-a-number\"\n"))
		require.Error(t, err)
		require.NotErrorIs(t, err, ErrReadConfig, "file was read fine, error must come from parsing")
	})

	t.Run("password missing in env", func(t *testing.T) {
		t.Setenv("POSTGRES_PASSWORD", "")

		cfg, err := New(writeConfig(t, validConfig))
		require.ErrorIs(t, err, ErrDBFieldRequired)
		require.ErrorContains(t, err, "password")
		require.Equal(t, Config{}, cfg, "on error config must be zero")
	})
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(c *Config)
		wantErr error
	}{
		{name: "valid", modify: func(_ *Config) {}},
		{name: "empty log level", modify: func(c *Config) { c.Logger.Level = "" }, wantErr: ErrLogLevelRequired},
		{name: "empty grpc host", modify: func(c *Config) { c.GRPC.Host = "" }, wantErr: ErrHostRequired},
		{name: "zero grpc port", modify: func(c *Config) { c.GRPC.Port = 0 }, wantErr: ErrInvalidPort},
		{name: "too big grpc port", modify: func(c *Config) { c.GRPC.Port = 65536 }, wantErr: ErrInvalidPort},
		{name: "empty db host", modify: func(c *Config) { c.Database.Host = "" }, wantErr: ErrDBFieldRequired},
		{name: "empty db name", modify: func(c *Config) { c.Database.Name = "" }, wantErr: ErrDBFieldRequired},
		{name: "empty db user", modify: func(c *Config) { c.Database.User = "" }, wantErr: ErrDBFieldRequired},
		{name: "empty db password", modify: func(c *Config) { c.Database.Password = "" }, wantErr: ErrDBFieldRequired},
		{name: "empty db ssl mode", modify: func(c *Config) { c.Database.SSLMode = "" }, wantErr: ErrDBFieldRequired},
		{name: "invalid db port", modify: func(c *Config) { c.Database.Port = -1 }, wantErr: ErrInvalidPort},
		{name: "zero login limit", modify: func(c *Config) { c.RateLimit.Login = 0 }, wantErr: ErrInvalidLimit},
		{name: "zero password limit", modify: func(c *Config) { c.RateLimit.Password = 0 }, wantErr: ErrInvalidLimit},
		{name: "negative ip limit", modify: func(c *Config) { c.RateLimit.IP = -1 }, wantErr: ErrInvalidLimit},
		{name: "zero interval", modify: func(c *Config) { c.RateLimit.Interval = 0 }, wantErr: ErrInvalidDuration},
		{
			name:    "negative cleanup interval",
			modify:  func(c *Config) { c.RateLimit.CleanupInterval = -time.Second },
			wantErr: ErrInvalidDuration,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validCfg()
			tt.modify(&cfg)

			err := cfg.validate()
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestDatabaseDSN(t *testing.T) {
	db := DatabaseConf{
		Host:     testDBHost,
		Port:     5432,
		Name:     "antibruteforce",
		User:     "abf",
		Password: "p@ss/word?",
		SSLMode:  testSSLMode,
	}

	require.Equal(t, "postgres://abf:p%40ss%2Fword%3F@localhost:5432/antibruteforce?sslmode=disable", db.DSN())
}

func TestServerAddress(t *testing.T) {
	require.Equal(t, "0.0.0.0:50051", ServerConf{Host: testHost, Port: 50051}.Address())
}
