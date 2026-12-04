/******************************************************************************
 *  File: internal/tools/dbmigrate/main.go
 *  Description: main module for main, with helper functions
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"os"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"
)

func main() {
	configPath := flag.String("config", config.GetDefaultConfigPath(), "config.yaml path")
	checkOnly := flag.Bool("check", false, "only check migration status")
	flag.Parse()

	if err := config.LoadConfig(*configPath); err != nil {
		log.Fatalf("load config failed: %v", err)
	}
	if err := kit.InitLogger("", config.GetLoggingLevel(), false); err != nil {
		log.Fatalf("init logger failed: %v", err)
	}
	defer kit.SyncLogger()

	dbCfg, err := core.ResolveDatabaseConfig(config.GetDatabaseConfig())
	if err != nil {
		log.Fatalf("resolve database failed: %v", err)
	}
	db, err := core.OpenDatabaseWithConfig(dbCfg)
	if err != nil {
		log.Fatalf("open database failed: %v", err)
	}
	sqlDB, err := db.DB()
	if err == nil {
		defer func() { _ = sqlDB.Close() }()
	}

	driver := dbCfg.Type
	if *checkOnly {
		if err := core.CheckVersionedMigrationStatus(db, driver); err != nil {
			log.Fatalf("migration check failed: %v", err)
		}
		log.Println("database migrations are up to date")
		os.Exit(0)
	}

	// Snapshot SQLite databases before applying schema changes so failed upgrades remain recoverable.
	core.BackupDatabaseBeforeMigrationForDB(db)
	if err := core.InitializeDatabaseSchema(db, driver); err != nil {
		log.Fatalf("initialize database schema failed: %v", err)
	}
	log.Println("database migrations applied")
}
