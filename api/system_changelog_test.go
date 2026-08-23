/******************************************************************************
 *  File: api/system_changelog_test.go
 *  Description: Unit tests for system_changelog module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-28
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"path/filepath"
	"sync"
	"testing"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestNormalizeChangelogLatestTagKeepsOnlyFirstLatest(t *testing.T) {
	items := []changelogFileItem{
		{Version: "3.4.5", Tag: "latest"},
		{Version: "3.4.4", Tag: "latest"},
		{Version: "3.4.3", Tag: "beta"},
	}

	normalizeChangelogLatestTag(items)

	require.Equal(t, "latest", items[0].Tag)
	require.Equal(t, "stable", items[1].Tag)
	require.Equal(t, "beta", items[2].Tag)
}

func TestSummarizeChangelogItems(t *testing.T) {
	items := []changelogFileItem{
		{Changes: []models.ChangeItem{
			{Type: "feature"},
			{Type: "fix"},
			{Type: "improve"},
			{Type: "security"},
		}},
		{Changes: []models.ChangeItem{
			{Type: "feature"},
			{Type: "feature"},
			{Type: "fix"},
		}},
	}

	require.Equal(t, changelogStatistics{Total: 2, Feature: 3, Fix: 2, Improve: 1}, summarizeChangelogItems(items))
	require.Equal(t, changelogStatistics{}, summarizeChangelogItems(nil))
}

func TestNormalizeChangelogPaginationMatchesResponseValues(t *testing.T) {
	page, pageSize := normalizeChangelogPagination(0, 0)
	require.Equal(t, 1, page)
	require.Equal(t, 10, pageSize)
	page, pageSize = normalizeChangelogPagination(-2, -5)
	require.Equal(t, 1, page)
	require.Equal(t, 10, pageSize)
}

func TestPaginateChangelogItemsAvoidsPaginationIntegerOverflow(t *testing.T) {
	items := []changelogFileItem{{Version: "1.0.0"}, {Version: "1.0.1"}}

	require.Empty(t, paginateChangelogItems(items, int(^uint(0)>>1), 2))
	require.Equal(t, items, paginateChangelogItems(items, 1, int(^uint(0)>>1)))
}

func setupChangelogFileTestEnv(t *testing.T) {
	t.Helper()

	oldConfig := config.ConfigData
	oldConfigPath := config.ConfigPath
	tempDir := t.TempDir()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")

	t.Cleanup(func() {
		config.ConfigData = oldConfig
		config.ConfigPath = oldConfigPath
	})
}

func TestModifyChangelogFileItemsSerializesConcurrentMutations(t *testing.T) {
	setupChangelogFileTestEnv(t)
	require.NoError(t, writeChangelogFileItems([]changelogFileItem{}))

	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	firstDone := make(chan error, 1)
	secondDone := make(chan error, 1)
	var start sync.WaitGroup
	start.Add(2)

	go func() {
		start.Done()
		_, err := modifyChangelogFileItems(func(items []changelogFileItem) ([]changelogFileItem, error) {
			close(firstEntered)
			<-releaseFirst
			return append(items, changelogFileItem{
				Version: "1.0.0",
				Changes: []models.ChangeItem{{Type: "fix", Desc: "first"}},
			}), nil
		})
		firstDone <- err
	}()

	<-firstEntered
	go func() {
		start.Done()
		_, err := modifyChangelogFileItems(func(items []changelogFileItem) ([]changelogFileItem, error) {
			return append(items, changelogFileItem{
				Version: "2.0.0",
				Changes: []models.ChangeItem{{Type: "fix", Desc: "second"}},
			}), nil
		})
		secondDone <- err
	}()
	start.Wait()

	select {
	case err := <-secondDone:
		t.Fatalf("second mutation completed while the first held the changelog lock: %v", err)
	default:
	}

	close(releaseFirst)
	require.NoError(t, <-firstDone)
	require.NoError(t, <-secondDone)

	items, err := loadChangelogFileItems()
	require.NoError(t, err)
	require.Len(t, items, 2)
	require.ElementsMatch(t, []string{"1.0.0", "2.0.0"}, []string{items[0].Version, items[1].Version})
}
