package config

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Server     ServerConfig
	IPLimits   IPLimitConfig
	AuthLimits AuthLimitConfig
}

type ServerConfig struct {
	Port string
	Host string

	ReadTimeout       time.Duration
	ReadHeaderTimeout time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
}

type IPLimitConfig struct {
	Rate  int
	Burst int
	Cache int
}
type AuthLimitConfig struct {
	Rate  float64
	Burst int
	Cache int
}

func (c *Config) Validate() error {
	if c == nil {
		return fmt.Errorf("конфигурация отсутствует")
	}

	if strings.TrimSpace(c.Server.Host) == "" {
		return fmt.Errorf("SERVER HOST не может быть пустым")
	}

	if strings.TrimSpace(c.Server.Host) != c.Server.Host {
		return fmt.Errorf("SERVER HOST содержит пробелы по краям")
	}

	if !strings.HasPrefix(c.Server.Port, ":") {
		return fmt.Errorf("SERVER PORT должен начинаться с двоеточия")
	}

	port, err := strconv.Atoi(strings.TrimPrefix(c.Server.Port, ":"))
	if err != nil {
		return fmt.Errorf("некорректный SERVER PORT %q: %w", c.Server.Port, err)
	}

	if port < 1 || port > 65535 {
		return fmt.Errorf("SERVER PORT должен быть в диапазоне 1–65535")
	}

	if c.IPLimits.Rate <= 0 {
		return fmt.Errorf("IP_RATE должен быть больше нуля")
	}

	if c.IPLimits.Burst <= 0 {
		return fmt.Errorf("IP_BURST должен быть больше нуля")
	}

	if c.IPLimits.Cache <= 0 {
		return fmt.Errorf("IP_CACHE должен быть больше нуля")
	}

	if c.AuthLimits.Rate <= 0 ||
		math.IsNaN(c.AuthLimits.Rate) ||
		math.IsInf(c.AuthLimits.Rate, 0) {
		return fmt.Errorf("AUTH_RATE должен быть положительным конечным числом")
	}

	if c.AuthLimits.Burst <= 0 {
		return fmt.Errorf("AUTH_BURST должен быть больше нуля")
	}

	if c.AuthLimits.Cache <= 0 {
		return fmt.Errorf("AUTH_CACHE должен быть больше нуля")
	}
	timeouts := []struct {
		name  string
		value time.Duration
	}{
		{"HTTP_READ_TIMEOUT", c.Server.ReadTimeout},
		{"HTTP_READ_HEADER_TIMEOUT", c.Server.ReadHeaderTimeout},
		{"HTTP_WRITE_TIMEOUT", c.Server.WriteTimeout},
		{"HTTP_IDLE_TIMEOUT", c.Server.IdleTimeout},
		{"HTTP_SHUTDOWN_TIMEOUT", c.Server.ShutdownTimeout},
	}

	for _, timeout := range timeouts {
		if timeout.value <= 0 {
			return fmt.Errorf(
				"%s должен быть больше нуля",
				timeout.name,
			)
		}
	}

	return nil
}

func Load() (*Config, error) {
	host, err := getStringEnv("HOST", "127.0.0.1")
	if err != nil {
		return nil, err
	}

	port, err := getStringEnv("PORT", "8080")
	if err != nil {
		return nil, err
	}

	if port[0] != ':' {
		port = ":" + port
	}

	ipRate, err := getIntEnv("IP_RATE", 2)
	if err != nil {
		return nil, err
	}

	ipBurst, err := getIntEnv("IP_BURST", 15)
	if err != nil {
		return nil, err
	}

	ipCache, err := getIntEnv("IP_CACHE", 100_000)
	if err != nil {
		return nil, err
	}
	authRate, err := getFloatEnv("AUTH_RATE", 0.1)
	if err != nil {
		return nil, err
	}

	authBurst, err := getIntEnv("AUTH_BURST", 5)
	if err != nil {
		return nil, err
	}

	authCache, err := getIntEnv("AUTH_CACHE", 10_000)
	if err != nil {
		return nil, err
	}

	readTimeout, err := getDurationEnv("HTTP_READ_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}

	readHeaderTimeout, err := getDurationEnv("HTTP_READ_HEADER_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}

	writeTimeout, err := getDurationEnv("HTTP_WRITE_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}

	idleTimeout, err := getDurationEnv("HTTP_IDLE_TIMEOUT", 15*time.Second)
	if err != nil {
		return nil, err
	}

	shutdownTimeout, err := getDurationEnv("HTTP_SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		Server: ServerConfig{
			Port:              port,
			Host:              host,
			ReadTimeout:       readTimeout,
			ReadHeaderTimeout: readHeaderTimeout,
			WriteTimeout:      writeTimeout,
			IdleTimeout:       idleTimeout,
			ShutdownTimeout:   shutdownTimeout,
		},
		IPLimits: IPLimitConfig{
			Rate:  ipRate,
			Burst: ipBurst,
			Cache: ipCache,
		},
		AuthLimits: AuthLimitConfig{
			Rate:  authRate,
			Burst: authBurst,
			Cache: authCache,
		},
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf(
			"ошибка проверки конфигурации: %w",
			err,
		)
	}

	return cfg, nil
}

func getStringEnv(key, defaultValue string) (string, error) {
	value, exists := os.LookupEnv(key)

	if !exists {
		return defaultValue, nil
	}

	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf(
			"переменная %s не может быть пустой",
			key,
		)
	}

	return value, nil
}

func getFloatEnv(key string, defaultValue float64) (float64, error) {
	value, exists := os.LookupEnv(key)

	if !exists {
		return defaultValue, nil
	}

	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf(
			"переменная %s: некорректное дробное число %q: %w",
			key, value, err,
		)
	}

	if parsed <= 0 || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, fmt.Errorf(
			"переменная %s: значение должно быть положительным конечным числом, получено %q",
			key, value,
		)
	}

	return parsed, nil
}

func getIntEnv(key string, defaultValue int) (int, error) {
	value, exists := os.LookupEnv(key)

	if !exists {
		return defaultValue, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf(
			"переменная %s: некорректное целое число %q: %w",
			key, value, err,
		)
	}

	if parsed <= 0 {
		return 0, fmt.Errorf(
			"переменная %s: значение должно быть больше нуля, получено %d",
			key, parsed,
		)
	}

	return parsed, nil
}
func getDurationEnv(key string, defaultValue time.Duration) (time.Duration, error) {
	value, exists := os.LookupEnv(key)

	if !exists {
		return defaultValue, nil
	}

	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf(
			"переменная %s: некорректная продолжительность %q: %w",
			key, value, err,
		)
	}

	if parsed <= 0 {
		return 0, fmt.Errorf(
			"переменная %s: продолжительность должна быть больше нуля",
			key,
		)
	}

	return parsed, nil
}
