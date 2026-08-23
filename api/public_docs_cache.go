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
	snapshot.mu.Lock()
	defer snapshot.mu.Unlock()

	if snapshot.ready {
		return append([]byte(nil), snapshot.body...), nil
	}

	body, err := ginjson.API.Marshal(build())
	if err != nil {
		return nil, err
	}

	snapshot.body = body
	snapshot.ready = true
	return append([]byte(nil), snapshot.body...), nil
}

var publicAPIDocsSnapshot = &apiDocsSnapshot{}
