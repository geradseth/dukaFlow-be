package db

import "github.com/geradseth/dukaFlow/core/config"

func loadPsqlConfig() config.DbConfig {
	cfg := config.LoadAppConfig("postgres")
	return cfg.DbConfig
}