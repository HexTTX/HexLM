/******************************************************************************
 *  File: sdk/go/xlm/keystore.go
 *  Description: xlm module for keystore, providing KeyStore
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-28
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package xlm

import (
	"crypto/rand"
	"sync"
)

type KeyStore struct {
	mu   sync.RWMutex
	data []byte
	mask []byte
}

func (ks *KeyStore) Set(value string) {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	ks.set(value)
}

func (ks *KeyStore) set(value string) {
	ks.clear()
	if value == "" {
		return
	}
	raw := []byte(value)
	ks.mask = make([]byte, len(raw))
	rand.Read(ks.mask)
	ks.data = make([]byte, len(raw))
	for i := range raw {
		ks.data[i] = raw[i] ^ ks.mask[i]
	}
}

func (ks *KeyStore) Get() string {
	ks.mu.RLock()
	defer ks.mu.RUnlock()
	if len(ks.data) == 0 {
		return ""
	}
	raw := make([]byte, len(ks.data))
	for i := range ks.data {
		raw[i] = ks.data[i] ^ ks.mask[i]
	}
	return string(raw)
}

func (ks *KeyStore) Empty() bool {
	ks.mu.RLock()
	defer ks.mu.RUnlock()
	return len(ks.data) == 0
}

func (ks *KeyStore) Clear() {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	ks.clear()
}

func (ks *KeyStore) clear() {
	for i := range ks.data {
		ks.data[i] = 0
	}
	for i := range ks.mask {
		ks.mask[i] = 0
	}
	ks.data = nil
	ks.mask = nil
}
