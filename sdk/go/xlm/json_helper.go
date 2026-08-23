/******************************************************************************
 *  File: sdk/go/xlm/json_helper.go
 *  Description: xlm module for json helper, with helper functions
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
	"encoding/json"
	"strconv"
	"strings"
)

func jsonGetString(data string, path string) string {
	v := jsonGetValue(data, path)
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func jsonGetInt(data string, path string, fallback ...int) int {
	def := 0
	if len(fallback) > 0 {
		def = fallback[0]
	}
	v := jsonGetValue(data, path)
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return def
	}
}

func jsonGetInt64(data string, path string, fallback ...int64) int64 {
	def := int64(0)
	if len(fallback) > 0 {
		def = fallback[0]
	}
	v := jsonGetValue(data, path)
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	default:
		return def
	}
}

func jsonGetBool(data string, path string) bool {
	v := jsonGetValue(data, path)
	b, ok := v.(bool)
	return ok && b
}

func jsonGetValue(data string, path string) interface{} {
	var obj interface{}
	if err := json.Unmarshal([]byte(data), &obj); err != nil {
		return nil
	}
	parts := strings.Split(path, ".")
	current := obj
	for _, part := range parts {
		if idx := strings.Index(part, "["); idx >= 0 {
			name := part[:idx]
			idxStr := part[idx+1 : len(part)-1]
			i, _ := strconv.Atoi(idxStr)
			if m, ok := current.(map[string]interface{}); ok {
				if arr, ok := m[name].([]interface{}); ok && i < len(arr) {
					current = arr[i]
					continue
				}
			}
			return nil
		}
		if m, ok := current.(map[string]interface{}); ok {
			current = m[part]
		} else {
			return nil
		}
	}
	return current
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

func jsonBuild(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}
