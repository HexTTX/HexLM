/******************************************************************************
 *  File: api/public_docs_cache_test.go
 *  Description: Unit tests for public_docs_cache module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-21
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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	ginjson "github.com/gin-gonic/gin/codec/json"
	"github.com/stretchr/testify/require"
)

func TestAPI005SnapshotSequentialReadsBuildOnce(t *testing.T) {
	snapshot := &apiDocsSnapshot{}
	var builds atomic.Int32
	builder := func() gin.H {
		builds.Add(1)
		return gin.H{"groups": []gin.H{{"id": "public"}}}
	}

	first, err := snapshot.get(builder)
	require.NoError(t, err)
	second, err := snapshot.get(builder)
	require.NoError(t, err)

	require.Equal(t, int32(1), builds.Load())
	require.JSONEq(t, string(first), string(second))
}

func TestAPI005SnapshotReturnsDefensiveCopies(t *testing.T) {
	snapshot := &apiDocsSnapshot{}
	builder := func() gin.H {
		return gin.H{"groups": []gin.H{{"id": "public"}}}
	}

	first, err := snapshot.get(builder)
	require.NoError(t, err)
	require.NotEmpty(t, first)
	first[1] = '!'

	second, err := snapshot.get(builder)
	require.NoError(t, err)
	require.JSONEq(t, `{"groups":[{"id":"public"}]}`, string(second))
	require.NotEqual(t, first[1], second[1])
}

func TestAPI005SnapshotConcurrentReadsDoNotShareMutableCacheBytes(t *testing.T) {
	snapshot := &apiDocsSnapshot{}
	builder := func() gin.H {
		return gin.H{"groups": []gin.H{{"id": "public"}}}
	}

	_, err := snapshot.get(builder)
	require.NoError(t, err)

	const callers = 8
	const iterations = 100
	start := make(chan struct{})
	errs := make(chan error, callers*2)
	var wg sync.WaitGroup
	startSnapshotCopyWorkers(&wg, snapshot, builder, start, errs, callers, iterations)

	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	body, err := snapshot.get(builder)
	require.NoError(t, err)
	require.JSONEq(t, `{"groups":[{"id":"public"}]}`, string(body))
}

func startSnapshotCopyWorkers(wg *sync.WaitGroup, snapshot *apiDocsSnapshot, builder func() gin.H, start <-chan struct{}, errs chan<- error, callers, iterations int) {
	for range callers {
		wg.Go(func() { mutateSnapshotCopies(snapshot, builder, start, errs, iterations) })
		wg.Go(func() { validateSnapshotCopies(snapshot, builder, start, errs, iterations) })
	}
}

func mutateSnapshotCopies(snapshot *apiDocsSnapshot, builder func() gin.H, start <-chan struct{}, errs chan<- error, iterations int) {
	<-start
	for range iterations {
		body, err := snapshot.get(builder)
		if err != nil {
			errs <- err
			return
		}
		body[1] = '!'
	}
}

func validateSnapshotCopies(snapshot *apiDocsSnapshot, builder func() gin.H, start <-chan struct{}, errs chan<- error, iterations int) {
	<-start
	for range iterations {
		body, err := snapshot.get(builder)
		if err != nil {
			errs <- err
			return
		}
		if !json.Valid(body) {
			errs <- fmt.Errorf("snapshot body is not valid JSON")
			return
		}
	}
}

func TestAPI005SnapshotConcurrentColdCacheBuildsOnce(t *testing.T) {
	snapshot := &apiDocsSnapshot{}
	var builds atomic.Int32
	builder := func() gin.H {
		builds.Add(1)
		return gin.H{"groups": []gin.H{{"id": "public"}}}
	}

	const requests = 16
	start := make(chan struct{})
	errs := make(chan error, requests)
	var wg sync.WaitGroup
	for range requests {
		wg.Go(func() {
			<-start
			_, err := snapshot.get(builder)
			errs <- err
		})
	}
	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, int32(1), builds.Load())
}

func TestAPI005SnapshotRetriesAfterMarshalFailure(t *testing.T) {
	snapshot := &apiDocsSnapshot{}
	var builds atomic.Int32
	builder := func() gin.H {
		if builds.Add(1) == 1 {
			return gin.H{"invalid": make(chan struct{})}
		}
		return gin.H{"groups": []gin.H{{"id": "public"}}}
	}

	_, err := snapshot.get(builder)
	require.Error(t, err)
	body, err := snapshot.get(builder)
	require.NoError(t, err)

	require.Equal(t, int32(2), builds.Load())
	require.JSONEq(t, `{"groups":[{"id":"public"}]}`, string(body))
}

func TestAPI005SnapshotRetriesAfterBuildFailure(t *testing.T) {
	snapshot := &apiDocsSnapshot{}
	var builds atomic.Int32
	builder := func() (gin.H, error) {
		if builds.Add(1) == 1 {
			return nil, fmt.Errorf("documentation assets are invalid")
		}
		return gin.H{"groups": []gin.H{{"id": "public"}}}, nil
	}

	_, err := snapshot.getWithError(builder)
	require.Error(t, err)
	body, err := snapshot.getWithError(builder)
	require.NoError(t, err)

	require.Equal(t, int32(2), builds.Load())
	require.JSONEq(t, `{"groups":[{"id":"public"}]}`, string(body))
}

func TestAPI005HandlerUsesPublishedSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)

	previous := publicAPIDocsSnapshot
	publicAPIDocsSnapshot = &apiDocsSnapshot{}
	t.Cleanup(func() {
		publicAPIDocsSnapshot = previous
	})

	_, err := publicAPIDocsSnapshot.get(func() gin.H {
		return gin.H{"groups": []gin.H{{"id": "cached-marker"}}}
	})
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	GetApiDocs(context)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "application/json; charset=utf-8", recorder.Header().Get("Content-Type"))
	require.JSONEq(t, `{"groups":[{"id":"cached-marker"}]}`, recorder.Body.String())
}

func TestAPI005HandlerKeepsPublicJSONContract(t *testing.T) {
	gin.SetMode(gin.TestMode)

	previous := publicAPIDocsSnapshot
	publicAPIDocsSnapshot = &apiDocsSnapshot{}
	t.Cleanup(func() {
		publicAPIDocsSnapshot = previous
	})

	docs, err := loadEmbeddedAPIDocs()
	require.NoError(t, err)
	expected, err := ginjson.API.Marshal(docs)
	require.NoError(t, err)

	responses := make([]*httptest.ResponseRecorder, 0, 2)
	for range 2 {
		recorder := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(recorder)
		GetApiDocs(context)
		responses = append(responses, recorder)
	}

	for _, response := range responses {
		require.Equal(t, http.StatusOK, response.Code)
		require.Equal(t, "application/json; charset=utf-8", response.Header().Get("Content-Type"))
		require.JSONEq(t, string(expected), response.Body.String())

		var payload map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
		require.Contains(t, payload, "groups")
	}
	require.JSONEq(t, responses[0].Body.String(), responses[1].Body.String())
}
