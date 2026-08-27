/******************************************************************************
 *  File: api/system_openapi.go
 *  Description: HTTP API handlers for system, exposing GetOpenAPIYAML, BuildOpenAPIDocument
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"
)

const openAPIVersion = "3.0.3"

// GetOpenAPIYAML 导出 OpenAPI 3 YAML 文档。
func GetOpenAPIYAML(c *gin.Context) {
	document, err := buildOpenAPIDocumentFromEmbeddedSource()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 102, "message": "OpenAPI 文档生成失败"})
		return
	}
	body, err := yaml.Marshal(document)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 102, "message": "OpenAPI 文档生成失败"})
		return
	}

	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", body)
}

// BuildOpenAPIDocument 将现有接口文档元数据转换为 OpenAPI 3 文档。
func BuildOpenAPIDocument() gin.H {
	document, err := buildOpenAPIDocumentFromEmbeddedSource()
	if err != nil {
		return nil
	}
	return document
}

func buildOpenAPIDocumentFromEmbeddedSource() (gin.H, error) {
	docs, err := loadEmbeddedAPIDocs()
	if err != nil {
		return nil, err
	}
	return buildOpenAPIDocument(docs), nil
}

func buildOpenAPIDocument(docs gin.H) gin.H {
	groups := toGinHList(docs["groups"])
	tags := make([]gin.H, 0, len(groups))
	paths := gin.H{}

	for _, group := range groups {
		groupName := stringValue(group["name"])
		tags = append(tags, gin.H{
			"name":        groupName,
			"description": stringValue(group["desc"]),
		})

		for _, endpoint := range toGinHList(group["endpoints"]) {
			path := openAPIPath(stringValue(endpoint["path"]))
			method := strings.ToLower(stringValue(endpoint["method"]))
			if path == "" || method == "" {
				continue
			}

			pathItem, ok := paths[path].(gin.H)
			if !ok {
				pathItem = gin.H{}
				paths[path] = pathItem
			}
			pathItem[method] = buildOpenAPIOperation(groupName, endpoint)
		}
	}

	return gin.H{
		"openapi": openAPIVersion,
		"info": gin.H{
			"title":       "HexLM API",
			"version":     Version,
			"description": "HexLM 后端接口文档，由内置接口文档元数据生成。",
		},
		"tags":  tags,
		"paths": paths,
		"components": gin.H{
			"securitySchemes": gin.H{
				"BearerAuth": gin.H{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "JWT",
				},
				"ClientSessionToken": gin.H{
					"type": "apiKey",
					"in":   "header",
					"name": "X-Session-Token",
				},
			},
		},
	}
}

func buildOpenAPIOperation(groupName string, endpoint gin.H) gin.H {
	params := toGinHList(endpoint["params"])
	operation := gin.H{
		"summary":     stringValue(endpoint["name"]),
		"description": stringValue(endpoint["desc"]),
		"tags":        []string{groupName},
		"responses":   buildOpenAPIResponses(endpoint),
	}
	if mode := stringValue(endpoint["request_payload_mode"]); mode != "" {
		operation["x-hexlm-request-payload-mode"] = mode
	}
	if mode := stringValue(endpoint["response_payload_mode"]); mode != "" {
		operation["x-hexlm-response-payload-mode"] = mode
	}

	parameters := buildOpenAPIParameters(params)
	if len(parameters) > 0 {
		operation["parameters"] = parameters
	}

	if requestBody := buildOpenAPIRequestBody(params, stringValue(endpoint["request_payload_mode"])); requestBody != nil {
		operation["requestBody"] = requestBody
	}

	if security := buildOpenAPISecurity(endpoint); len(security) > 0 {
		operation["security"] = security
	}

	return operation
}

func buildOpenAPIParameters(params []gin.H) []gin.H {
	parameters := make([]gin.H, 0, len(params))
	for _, param := range params {
		location := stringValue(param["type"])
		if !isOpenAPIParameterLocation(location) {
			continue
		}

		required := boolValue(param["required"])
		if location == "path" {
			required = true
		}

		parameters = append(parameters, gin.H{
			"name":        stringValue(param["name"]),
			"in":          location,
			"required":    required,
			"description": stringValue(param["desc"]),
			"schema":      gin.H{"type": "string"},
		})
	}
	return parameters
}

func buildOpenAPIRequestBody(params []gin.H, payloadMode string) gin.H {
	bodyParams := make([]gin.H, 0, len(params))
	for _, param := range params {
		if isOpenAPIParameterLocation(stringValue(param["type"])) {
			continue
		}
		bodyParams = append(bodyParams, param)
	}
	if len(bodyParams) == 0 {
		return nil
	}

	if payloadMode == "encrypted" {
		return gin.H{
			"required": true,
			"content": gin.H{"application/octet-stream": gin.H{
				"schema": gin.H{"type": "string", "format": "byte", "description": "Base64-encoded encrypted request payload."},
			}},
		}
	}

	return gin.H{
		"required": hasRequiredField(bodyParams),
		"content": gin.H{
			"application/json": gin.H{
				"schema": schemaObjectFromFields(bodyParams),
			},
		},
	}
}

func buildOpenAPIResponses(endpoint gin.H) gin.H {
	mediaType := "application/json"
	encrypted := stringValue(endpoint["response_payload_mode"]) == "encrypted"
	if encrypted {
		mediaType = "application/octet-stream"
	}
	if stringValue(endpoint["path"]) == "/api/v1/openapi.yaml" {
		mediaType = "application/yaml"
	}

	response := gin.H{
		"description": "成功响应",
	}
	content := gin.H{}
	media := gin.H{}

	if encrypted {
		media["schema"] = gin.H{"type": "string", "format": "byte", "description": "Base64-encoded encrypted response payload."}
	} else if responseSchema := schemaObjectFromFields(toGinHList(endpoint["response_schema"])); responseSchema != nil {
		media["schema"] = responseSchema
	} else if example, ok := responseExample(endpoint); ok {
		media["schema"] = inferOpenAPISchema(example)
	}

	if example, ok := responseExample(endpoint); ok {
		media["example"] = example
	}

	if len(media) > 0 {
		content[mediaType] = media
		response["content"] = content
	}
	if encrypted {
		response["headers"] = gin.H{
			"X-Encrypted":       gin.H{"schema": gin.H{"type": "string"}, "description": "Encrypted payload marker."},
			"X-Encryption-Mode": gin.H{"schema": gin.H{"type": "string"}},
			"X-Timestamp":       gin.H{"schema": gin.H{"type": "string"}},
		}
	}

	return gin.H{
		"200": response,
	}
}

func buildOpenAPISecurity(endpoint gin.H) []gin.H {
	if !boolValue(endpoint["auth"]) {
		return nil
	}

	if strings.HasPrefix(stringValue(endpoint["path"]), "/api/v1/") {
		return []gin.H{{"BearerAuth": []string{}}}
	}
	return []gin.H{{"ClientSessionToken": []string{}}}
}

func schemaObjectFromFields(fields []gin.H) gin.H {
	if len(fields) == 0 {
		return nil
	}

	properties := gin.H{}
	required := make([]string, 0, len(fields))
	for _, field := range fields {
		name := stringValue(field["name"])
		if name == "" {
			continue
		}
		properties[name] = schemaFromField(field)
		if boolValue(field["required"]) {
			required = append(required, name)
		}
	}

	schema := gin.H{
		"type":       "object",
		"properties": properties,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func schemaFromField(field gin.H) gin.H {
	fieldType := openAPISchemaType(stringValue(field["type"]))
	fields := toGinHList(field["fields"])

	switch fieldType {
	case "object":
		schema := gin.H{"type": "object"}
		if nested := schemaObjectFromFields(fields); nested != nil {
			schema["properties"] = nested["properties"]
			if required, ok := nested["required"]; ok {
				schema["required"] = required
			}
		}
		return schema
	case "array":
		items := gin.H{}
		if nested := schemaObjectFromFields(fields); nested != nil {
			items = nested
		}
		return gin.H{
			"type":  "array",
			"items": items,
		}
	default:
		return gin.H{"type": fieldType}
	}
}

func inferOpenAPISchema(value any) gin.H {
	switch typed := value.(type) {
	case map[string]any:
		properties := gin.H{}
		for key, child := range typed {
			properties[key] = inferOpenAPISchema(child)
		}
		return gin.H{"type": "object", "properties": properties}
	case []any:
		items := gin.H{}
		if len(typed) > 0 {
			items = inferOpenAPISchema(typed[0])
		}
		return gin.H{"type": "array", "items": items}
	case bool:
		return gin.H{"type": "boolean"}
	case float64:
		return gin.H{"type": "number"}
	case string:
		return gin.H{"type": "string"}
	case nil:
		return gin.H{"nullable": true}
	default:
		return gin.H{"type": "string"}
	}
}

func responseExample(endpoint gin.H) (any, bool) {
	raw := stringValue(endpoint["response"])
	if strings.TrimSpace(raw) == "" {
		return nil, false
	}

	var example any
	if err := json.Unmarshal([]byte(raw), &example); err != nil {
		return nil, false
	}
	return example, true
}

func openAPIPath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, ":") && len(part) > 1 {
			parts[i] = "{" + strings.TrimPrefix(part, ":") + "}"
		}
	}
	return strings.Join(parts, "/")
}

func openAPISchemaType(fieldType string) string {
	switch fieldType {
	case "number", "boolean", "object", "array", "string":
		return fieldType
	default:
		return "string"
	}
}

func isOpenAPIParameterLocation(value string) bool {
	return value == "header" || value == "query" || value == "path"
}

func hasRequiredField(fields []gin.H) bool {
	for _, field := range fields {
		if boolValue(field["required"]) {
			return true
		}
	}
	return false
}

func toGinHList(value any) []gin.H {
	switch typed := value.(type) {
	case []gin.H:
		return typed
	case []any:
		items := make([]gin.H, 0, len(typed))
		for _, item := range typed {
			if mapped, ok := item.(gin.H); ok {
				items = append(items, mapped)
				continue
			}
			if mapped, ok := item.(map[string]any); ok {
				items = append(items, gin.H(mapped))
			}
		}
		return items
	default:
		return nil
	}
}

func stringValue(value any) string {
	if typed, ok := value.(string); ok {
		return typed
	}
	return ""
}

func boolValue(value any) bool {
	if typed, ok := value.(bool); ok {
		return typed
	}
	return false
}
