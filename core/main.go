package main

import (
	"log"

	"github.com/geradseth/dukaFlow/core/config"
	"github.com/geradseth/dukaFlow/core/db"
	"github.com/geradseth/dukaFlow/routers"
)

func main() {

	// 1. Initialize DB
	database, err := db.InitPostgreSQLDB()
	if err != nil {
		log.Fatalf("Error occurred during database processing: %v\n", err)
	}

	// 2. Setup and run router (passing the db or bootstrapped handlers)
	// Option A: Pass DB to a setup router function, OR
	// Option B: Use a server container struct.
	// Let's look at Option A which matches your current flow best:

	router, err := routers.SetupRouter(database)
	if err != nil {
		log.Fatalf("Error occurred during router setup: %v\n", err)
	}

	// 3. Start server
	config.StartServer(router)

}
