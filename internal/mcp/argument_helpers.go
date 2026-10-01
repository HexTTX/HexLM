/******************************************************************************
 *  File: internal/mcp/argument_helpers.go
 *  Description: MCP tools for argument helpers, with helper functions
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-21
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package mcp

import (
	"encoding/json"
	"errors"
	"strings"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

var errMCPInvalidRawArguments = errors.New("invalid MCP tool arguments")

// ErrToolAppNotAuthorized refuses a line the caller may not use.
var ErrToolAppNotAuthorized = errors.New("MCP tool is not authorized for this application")

// maxMCPKeywordRunes bounds the free-text keyword a list or search tool accepts.
const maxMCPKeywordRunes = 100

func parseMCPRawArguments(request *mcpgo.CallToolRequest) (map[string]json.RawMessage, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return nil, nil
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return nil, errMCPInvalidRawArguments
	}
	return raw, nil
}

func hasOnlyMCPArguments(raw map[string]json.RawMessage, allowed ...string) bool {
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, key := range allowed {
		allowedSet[key] = struct{}{}
	}
	for key := range raw {
		if _, ok := allowedSet[key]; !ok {
			return false
		}
	}
	return true
}

func decodeMCPOptionalString(raw map[string]json.RawMessage, key string, target *string) bool {
	value, ok := raw[key]
	if !ok {
		return true
	}
	return !isJSONNull(value) && json.Unmarshal(value, target) == nil
}

func decodeMCPOptionalInt(raw map[string]json.RawMessage, key string, target *int) bool {
	value, ok := raw[key]
	if !ok {
		return true
	}
	return !isJSONNull(value) && json.Unmarshal(value, target) == nil
}

func decodeRequiredMCPInt(raw map[string]json.RawMessage, key string, target *int) bool {
	value, ok := raw[key]
	return ok && !isJSONNull(value) && json.Unmarshal(value, target) == nil
}

func decodeRequiredMCPString(raw map[string]json.RawMessage, key string, target *string) bool {
	value, ok := raw[key]
	return ok && !isJSONNull(value) && json.Unmarshal(value, target) == nil
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}
