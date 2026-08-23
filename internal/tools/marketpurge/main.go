/******************************************************************************
 *  File: internal/tools/marketpurge/main.go
 *  Description: main module for main, with helper functions
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-29
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package main

import (
	"flag"
	"log"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/maintenance"
)

func main() {
	configPath := flag.String("config", config.GetDefaultConfigPath(), "config.yaml path")
	flag.Parse()

	if err := config.LoadConfig(*configPath); err != nil {
		log.Fatalf("load config failed: %v", err)
	}

	db, err := core.OpenDatabaseWithConfig(config.GetDatabaseConfig())
	if err != nil {
		log.Fatalf("open database failed: %v", err)
	}
	sqlDB, err := db.DB()
	if err == nil {
		defer func() { _ = sqlDB.Close() }()
	}

	summary, err := maintenance.PurgeSoftDeletedMarketRecords(db)
	if err != nil {
		log.Fatalf("purge soft-deleted market records failed: %v", err)
	}

	log.Printf(
		"purged soft-deleted market records: products=%d payment_channels=%d promotions=%d",
		summary.Products,
		summary.PaymentChannels,
		summary.Promotions,
	)
}
