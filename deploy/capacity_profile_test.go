/******************************************************************************
 *  File: deploy/capacity_profile_test.go
 *  Description: Unit tests for capacity_profile module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-26
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package deploy_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEmbeddedMicroComposeProfileUsesOneCoreOneGiBBudget(t *testing.T) {
	compose := readCompose(t, "compose/docker-compose.sqlite.yml")
	services := compose["services"].(map[string]interface{})
	hexlm := services["hexlm"].(map[string]interface{})

	require.Equal(t, "${HEXLM_MEM_LIMIT:-384m}", hexlm["mem_limit"])
	require.NotContains(t, services, "redis")
}

func TestEmbeddedLiteComposeProfilesBoundDatabaseAndPoolBudget(t *testing.T) {
	for _, test := range []struct {
		name       string
		path       string
		databaseID string
	}{
		{name: "mysql", path: "compose/docker-compose.yml", databaseID: "mysql"},
		{name: "postgres", path: "compose/docker-compose.postgres.yml", databaseID: "postgres"},
	} {
		t.Run(test.name, func(t *testing.T) {
			compose := readCompose(t, test.path)
			services := compose["services"].(map[string]interface{})
			hexlm := services["hexlm"].(map[string]interface{})
			database := services[test.databaseID].(map[string]interface{})
			env := hexlm["environment"].(map[string]interface{})

			require.Equal(t, "${HEXLM_MEM_LIMIT:-384m}", hexlm["mem_limit"])
			require.Equal(t, "${HEXLM_DATABASE_MEM_LIMIT:-512m}", database["mem_limit"])
			require.Equal(t, "${DB_MAX_IDLE_CONNS:-4}", env["DB_MAX_IDLE_CONNS"])
			require.Equal(t, "${DB_MAX_OPEN_CONNS:-10}", env["DB_MAX_OPEN_CONNS"])
			require.Equal(t, "${DB_CONN_MAX_LIFETIME:-1800}", env["DB_CONN_MAX_LIFETIME"])
			require.Equal(t, "${DB_CONN_MAX_IDLE_TIME:-300}", env["DB_CONN_MAX_IDLE_TIME"])
		})
	}
}

func TestExternalComposeProfileUsesApplicationSideDatabaseBudget(t *testing.T) {
	compose := readCompose(t, "compose/docker-compose.external.yml")
	services := compose["services"].(map[string]interface{})
	hexlm := services["hexlm"].(map[string]interface{})
	env := hexlm["environment"].(map[string]interface{})

	require.Contains(t, services, "dbmigrate")
	require.NotContains(t, services, "mysql")
	require.NotContains(t, services, "postgres")
	require.NotContains(t, services, "redis")
	require.Equal(t, "${HEXLM_MEM_LIMIT:-512m}", hexlm["mem_limit"])
	require.Equal(t, "${DB_MAX_IDLE_CONNS:-4}", env["DB_MAX_IDLE_CONNS"])
	require.Equal(t, "${DB_MAX_OPEN_CONNS:-10}", env["DB_MAX_OPEN_CONNS"])
	require.Equal(t, "${DB_CONN_MAX_LIFETIME:-1800}", env["DB_CONN_MAX_LIFETIME"])
	require.Equal(t, "${DB_CONN_MAX_IDLE_TIME:-300}", env["DB_CONN_MAX_IDLE_TIME"])
}

func TestEmbeddedStandardEnvironmentExamplesDeclareExplicitBudgets(t *testing.T) {
	for _, test := range []struct {
		name       string
		path       string
		databaseID string
	}{
		{name: "mysql", path: "env/.env.standard.mysql.example", databaseID: "mysql"},
		{name: "postgres", path: "env/.env.standard.postgres.example", databaseID: "postgres"},
	} {
		t.Run(test.name, func(t *testing.T) {
			env := readText(t, test.path)

			require.Contains(t, env, "DB_TYPE="+test.databaseID)
			require.Contains(t, env, "HEXLM_MEM_LIMIT=768m")
			require.Contains(t, env, "HEXLM_DATABASE_MEM_LIMIT=1536m")
			require.Contains(t, env, "REDIS_MEM_LIMIT=384m")
			require.Contains(t, env, "REDIS_MAX_MEMORY=256mb")
			require.Contains(t, env, "DB_MAX_IDLE_CONNS=10")
			require.Contains(t, env, "DB_MAX_OPEN_CONNS=25")
			require.Contains(t, env, "DB_CONN_MAX_LIFETIME=1800")
			require.Contains(t, env, "DB_CONN_MAX_IDLE_TIME=300")
		})
	}
}

func TestEmbeddedEnvironmentExamplesDeclareTheirCapacityBudgets(t *testing.T) {
	sqliteEnv := readText(t, "env/.env.sqlite.example")
	require.Contains(t, sqliteEnv, "HEXLM_MEM_LIMIT=384m")
	require.Contains(t, sqliteEnv, "REDIS_ENABLED=false")
	require.Contains(t, sqliteEnv, "QUEUE_WORKERS=1")

	for _, path := range []string{"env/.env.example", "env/.env.postgres.example"} {
		t.Run(path, func(t *testing.T) {
			env := readText(t, path)
			require.Contains(t, env, "HEXLM_MEM_LIMIT=384m")
			require.Contains(t, env, "HEXLM_DATABASE_MEM_LIMIT=512m")
			require.Contains(t, env, "REDIS_MEM_LIMIT=192m")
			require.Contains(t, env, "REDIS_MAX_MEMORY=128mb")
			require.Contains(t, env, "DB_MAX_IDLE_CONNS=4")
			require.Contains(t, env, "DB_MAX_OPEN_CONNS=10")
			require.Contains(t, env, "DB_CONN_MAX_LIFETIME=1800")
			require.Contains(t, env, "DB_CONN_MAX_IDLE_TIME=300")
		})
	}
}
