/******************************************************************************
 *  File: database/models/announcement_task_test.go
 *  Description: Unit tests for announcement_task
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-25
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import (
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAnnouncementTaskBeforeCreateAssignsAndPreservesTaskID(t *testing.T) {
	task := &AnnouncementTask{}
	require.NoError(t, task.BeforeCreate(nil))
	require.NotEmpty(t, task.TaskID)
	_, err := uuid.Parse(task.TaskID)
	require.NoError(t, err)

	generatedID := task.TaskID
	require.NoError(t, task.BeforeCreate(nil))
	require.Equal(t, generatedID, task.TaskID)

	explicit := &AnnouncementTask{TaskID: "task-provided-by-caller"}
	require.NoError(t, explicit.BeforeCreate(nil))
	require.Equal(t, "task-provided-by-caller", explicit.TaskID)
}

func TestAnnouncementTaskBeforeCreateGeneratesUniqueIDsConcurrently(t *testing.T) {
	const taskCount = 64

	ids := make(chan string, taskCount)
	errs := make(chan error, taskCount)
	var workers sync.WaitGroup
	for range taskCount {
		workers.Add(1)
		go func() {
			defer workers.Done()
			task := &AnnouncementTask{}
			if err := task.BeforeCreate(nil); err != nil {
				errs <- err
				return
			}
			ids <- task.TaskID
		}()
	}
	workers.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	uniqueIDs := make(map[string]struct{}, taskCount)
	for id := range ids {
		_, err := uuid.Parse(id)
		require.NoError(t, err)
		_, duplicate := uniqueIDs[id]
		require.False(t, duplicate)
		uniqueIDs[id] = struct{}{}
	}
	require.Len(t, uniqueIDs, taskCount)
}
