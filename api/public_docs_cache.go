/******************************************************************************
 *  File: api/public_docs_cache.go
 *  Description: HTTP API handlers for public docs cache, providing apiDocsSnapshot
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
	"sync"

	"github.com/gin-gonic/gin"
	ginjson "github.com/gin-gonic/gin/codec/json"
)

type apiDocsSnapshot struct {
	mu    sync.Mutex
	ready bool
	body  []byte
}

func (snapshot *apiDocsSnapshot) get(build func() gin.H) ([]byte, error) {
	return snapshot.getWithError(func() (gin.H, error) {
		return build(), nil
	})
}

func (snapshot *apiDocsSnapshot) getWithError(build func() (gin.H, error)) ([]byte, error) {
	snapshot.mu.Lock()
	defer snapshot.mu.Unlock()

	if snapshot.ready {
		return append([]byte(nil), snapshot.body...), nil
	}

	document, err := build()
	if err != nil {
		return nil, err
	}

	body, err := ginjson.API.Marshal(document)
	if err != nil {
		return nil, err
	}

	snapshot.body = body
	snapshot.ready = true
	return append([]byte(nil), snapshot.body...), nil
}

var publicAPIDocsSnapshot = &apiDocsSnapshot{}
