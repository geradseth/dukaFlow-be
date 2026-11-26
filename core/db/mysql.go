package db

import "github.com/geradseth/dukaFlow/core/config"

func loadMySQLConfig() config.DbConfig {
	return config.LoadAppConfig("mysql").DbConfig
}