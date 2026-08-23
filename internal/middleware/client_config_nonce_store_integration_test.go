//go:build integration
/******************************************************************************
 *  File: internal/middleware/client_config_nonce_store_integration_test.go
 *  Description: Unit tests for client_config_nonce_store_integration module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-15
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/


package middleware

import (
	"context"
	"fmt"
	"io"
	"log"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type nonceStoreIntegrationTarget struct {
	name          string
	driver        string
	image         string
	containerPort string
	runArgs       []string
	open          func(port string) (*gorm.DB, error)
}

func TestClientConfigNonceStoreIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping Docker integration test in short mode")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("Docker is required for nonce-store integration tests")
	}
	mysqlDriver.SetLogger(log.New(io.Discard, "", 0))

	targets := []nonceStoreIntegrationTarget{
		{
			name:          "mysql",
			driver:        "mysql",
			image:         "mysql:8.4",
			containerPort: "3306/tcp",
			runArgs: []string{
				"--env", "MYSQL_ROOT_PASSWORD=nonce-test-password",
				"--env", "MYSQL_DATABASE=hexlm_nonce",
				"--publish", "3306",
			},
			open: func(port string) (*gorm.DB, error) {
				return gorm.Open(gormmysql.Open(fmt.Sprintf("root:nonce-test-password@tcp(127.0.0.1:%s)/hexlm_nonce?parseTime=true&loc=UTC", port)), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
			},
		},
		{
			name:          "postgres",
			driver:        "postgres",
			image:         "postgres:16-alpine",
			containerPort: "5432/tcp",
			runArgs: []string{
				"--env", "POSTGRES_PASSWORD=nonce-test-password",
				"--env", "POSTGRES_DB=hexlm_nonce",
				"--publish", "5432",
			},
			open: func(port string) (*gorm.DB, error) {
				return gorm.Open(postgres.Open(fmt.Sprintf("host=127.0.0.1 port=%s user=postgres password=nonce-test-password dbname=hexlm_nonce sslmode=disable TimeZone=UTC", port)), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
			},
		},
	}

	for _, target := range targets {
		t.Run(target.name, func(t *testing.T) {
			db := startNonceStoreIntegrationDatabase(t, target)
			require.NoError(t, db.AutoMigrate(
				&models.Order{},
				&models.WebhookDelivery{},
				&models.App{},
				&models.AnnouncementTask{},
			))
			require.NoError(t, core.ApplyVersionedMigrations(db, target.driver))
			require.True(t, db.Migrator().HasTable(&models.ClientConfigNonce{}))

			now := time.Now().UTC().Truncate(time.Microsecond)
			stored, err := CheckAndStoreClientConfigNonce(context.Background(), db, "app-integration", "nonce-duplicate", now)
			require.NoError(t, err)
			require.True(t, stored, "the first nonce use must succeed")

			stored, err = CheckAndStoreClientConfigNonce(context.Background(), db, "app-integration", "nonce-duplicate", now)
			require.NoError(t, err)
			require.False(t, stored, "the same nonce must be rejected as a replay")

			requireSingleConcurrentNonceSuccess(t, db, now)
		})
	}
}

func startNonceStoreIntegrationDatabase(t *testing.T, target nonceStoreIntegrationTarget) *gorm.DB {
	t.Helper()
	name := "hexlm-nonce-" + target.name + "-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	args := []string{"run", "--detach", "--rm", "--name", name}
	args = append(args, target.runArgs...)
	args = append(args, target.image)
	output, err := exec.Command("docker", args...).CombinedOutput()
	require.NoErrorf(t, err, "start %s container: %s", target.name, output)
	t.Cleanup(func() {
		cleanupOutput, cleanupErr := exec.Command("docker", "rm", "--force", name).CombinedOutput()
		if cleanupErr != nil && !strings.Contains(string(cleanupOutput), "No such container") {
			t.Errorf("remove %s container: %v: %s", target.name, cleanupErr, cleanupOutput)
		}
	})

	portOutput, err := exec.Command("docker", "inspect", "--format", "{{(index (index .NetworkSettings.Ports \""+target.containerPort+"\") 0).HostPort}}", name).CombinedOutput()
	require.NoErrorf(t, err, "inspect %s port: %s", target.name, portOutput)
	port := strings.TrimSpace(string(portOutput))
	require.NotEmpty(t, port)

	deadline := time.Now().Add(90 * time.Second)
	for {
		db, openErr := target.open(port)
		if openErr == nil {
			sqlDB, sqlErr := db.DB()
			if sqlErr == nil && sqlDB.Ping() == nil {
				t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
				return db
			}
			if sqlDB != nil {
				_ = sqlDB.Close()
			}
		}
		if time.Now().After(deadline) {
			logs, _ := exec.Command("docker", "logs", name).CombinedOutput()
			t.Fatalf("%s did not become ready within 90s: %v\n%s", target.name, openErr, logs)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func requireSingleConcurrentNonceSuccess(t *testing.T, db *gorm.DB, now time.Time) {
	t.Helper()
	const attempts = 48
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	results := make(chan bool, attempts)
	errs := make(chan error, attempts)
	start := make(chan struct{})
	var waitGroup sync.WaitGroup
	for range attempts {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			stored, err := CheckAndStoreClientConfigNonce(ctx, db, "app-integration", "nonce-concurrent", now)
			results <- stored
			errs <- err
		}()
	}
	close(start)
	waitGroup.Wait()
	close(results)
	close(errs)

	successes := 0
	for stored := range results {
		if stored {
			successes++
		}
	}
	for err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, 1, successes, "the composite unique key must allow exactly one concurrent nonce use")
}
