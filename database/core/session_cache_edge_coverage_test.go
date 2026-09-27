/******************************************************************************
 *  File: database/core/session_cache_edge_coverage_test.go
 *  Description: Supplementary coverage tests for session_cache_edge
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"testing"
	"time"
)

type sessionCacheErrorBackend struct {
	values     map[string]string
	getErr     error
	setErr     error
	deleteErr  error
	setCalls   int
	deleteCall int
}

func (c *sessionCacheErrorBackend) Get(key string) (string, error) {
	if c.getErr != nil {
		return "", c.getErr
	}
	return c.values[key], nil
}

func (c *sessionCacheErrorBackend) Set(key, value string, _ time.Duration) error {
	c.setCalls++
	if c.setErr != nil {
		return c.setErr
	}
	c.values[key] = value
	return nil
}

func (c *sessionCacheErrorBackend) Delete(key string) error {
	c.deleteCall++
	if c.deleteErr != nil {
		return c.deleteErr
	}
	delete(c.values, key)
	return nil
}

func TestDeleteSessionCacheIsSafeWithoutBackend(t *testing.T) {
	oldCache := Cache
	t.Cleanup(func() { Cache = oldCache })
	Cache = nil
	DeleteSessionCache("missing")
}
