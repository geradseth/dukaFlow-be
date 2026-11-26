package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

type DbConfig struct {
	DBDriver      string
	DBHost        string
	DBPort        string
	DBUser        string
	DBPassword    string
	DBName        string
	DBSSLMode     string
	DBAutoMigrate bool
	DBShowSQL     bool
}

type AppConfig struct {
	AppName            string
	AppVersion         string
	AppEnv             string
	AppPort            string
	DbConfig           DbConfig
	JWTSecret          string
	JWTExpiry          int
	CORSAllowedOrigins []string
	AdminSeedPassword  string
	RedisHost          string
	RedisPort          int
	RedisPassword      string
	RedisDB            int
}

func LoadAppConfig(drv string) *AppConfig {
	// 2. Extract values using os.Getenv or fall back to defaults
	autoMigrate, _ := strconv.ParseBool(getEnv("DB_AUTO_MIGRATE", "true"))
	showSQL, _ := strconv.ParseBool(getEnv("DB_SHOW_SQL", "true"))

	if drv == "" {
		drv = "postgres"
	}

	cfg := &AppConfig{
		AppName:    getEnv("APP_NAME", "DUKA FLOW"),
		AppVersion: getEnv("APP_VERSION", "latest"),
		AppEnv:     getEnv("APP_ENV", "development"),
		AppPort:    getEnv("APP_PORT", "3000"),
		DbConfig: DbConfig{
			DBDriver:      getEnv("DB_DRIVER", drv),
			DBHost:        getEnv("DB_HOST", "localhost"),
			DBPort:        getEnv("DB_PORT", "5432"),
			DBUser:        getEnv("DB_USER", "gouser"),
			DBPassword:    getEnv("DB_PASSWORD", "g0lang"),
			DBName:        getEnv("DB_NAME", "dukaflow"),
			DBSSLMode:     getEnv("DB_SSL_MODE", "disable"),
			DBAutoMigrate: autoMigrate,
			DBShowSQL:     showSQL,
		},
		JWTSecret:          getEnv("JWT_SECRET", "gufTz+wMJfVsH6eAhTN+uV8/NfSJdz2SULPCP+7XtmI="),
		JWTExpiry:          getEnvAsInt(getEnv("JWT_EXPIRY", "24"), 24), // default to 24 hours
		CORSAllowedOrigins: splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://207.0.0.1:4300, http://localhost:4300, http://0.0.0.0:4300,")),
		AdminSeedPassword:  getEnv("ADMIN_SEED_PASSWORD", "Mwandwanga@1234"),
		RedisHost:          getEnv("REDIS_HOST", "localhost"),
		RedisPort:          getEnvAsInt("REDIS_PORT", 6379),
		RedisPassword:      getEnv("REDIS_PASSWORD", ""),
		RedisDB:            getEnvAsInt("REDIS_DB", 0),
	}

	fmt.Printf("\n[%s]: Configuration Loaded for City Connect Platform, \nRunning at [%s]:[%s]\nDatabase is at [%s %s %s]", cfg.AppName, "127.0.0.1", cfg.AppPort, cfg.DbConfig.DBHost, cfg.DbConfig.DBPort, cfg.DbConfig.DBName)

	return cfg
}

func getEnv(key string, defaultValue string) string {
	found, exists := os.LookupEnv(key)
	if exists {
		return found
	}
	return defaultValue
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}

	var values []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			values = append(values, part)
		}
	}
	return values
}

func getEnvAsInt(name string, defaultVal int) int {
	valueStr := getEnv(name, "")

	if valueStr == "" {
		return defaultVal
	}

	value, err := strconv.Atoi(valueStr)

	if err != nil {
		log.Printf("Warning: Invalid integer value for %s. Using default %d", name, defaultVal)
		return defaultVal
	}

	return value
}
