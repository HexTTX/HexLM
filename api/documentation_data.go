/******************************************************************************
 *  File: api/documentation_data.go
 *  Description: Embedded, validated source for public API documentation metadata
 ******************************************************************************/

package api

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

const apiDocumentationDataVersion = 1

//go:embed docdata/*.json docdata/groups/*.json
var apiDocumentationData embed.FS

type apiDocumentationManifest struct {
	Version int                             `json:"version"`
	Groups  []apiDocumentationManifestGroup `json:"groups"`
}

type apiDocumentationManifestGroup struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// apiDocFieldConstraint is part of the public documentation JSON contract.
type apiDocFieldConstraint struct {
	Enum      []string `json:"enum,omitempty"`
	Format    string   `json:"format,omitempty"`
	Minimum   *float64 `json:"minimum,omitempty"`
	Maximum   *float64 `json:"maximum,omitempty"`
	Unit      string   `json:"unit,omitempty"`
	Sensitive bool     `json:"sensitive,omitempty"`
}

func loadEmbeddedAPIDocs() (gin.H, error) {
	return loadAPIDocsFromFS(apiDocumentationData)
}

func loadAPIDocsFromFS(assets fs.FS) (gin.H, error) {
	manifest, err := loadDocumentationManifest(assets)
	if err != nil {
		return nil, err
	}

	shared, err := loadDocumentationJSONObject(assets, "docdata/shared.json")
	if err != nil {
		return nil, fmt.Errorf("load shared documentation metadata: %w", err)
	}
	errorCodes, err := validateDocumentationSharedData(shared)
	if err != nil {
		return nil, err
	}

	groups, err := loadDocumentationGroups(assets, manifest.Groups, errorCodes)
	if err != nil {
		return nil, err
	}

	return gin.H{
		"groups":         groups,
		"error_codes":    shared["error_codes"],
		"headers":        shared["headers"],
		"sign_algorithm": shared["sign_algorithm"],
	}, nil
}

func loadDocumentationManifest(assets fs.FS) (*apiDocumentationManifest, error) {
	manifestBytes, err := fs.ReadFile(assets, "docdata/manifest.json")
	if err != nil {
		return nil, fmt.Errorf("read documentation manifest: %w", err)
	}

	var manifest apiDocumentationManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return nil, fmt.Errorf("decode documentation manifest: %w", err)
	}
	if manifest.Version != apiDocumentationDataVersion {
		return nil, fmt.Errorf("unsupported documentation manifest version %d", manifest.Version)
	}
	if len(manifest.Groups) == 0 {
		return nil, fmt.Errorf("documentation manifest does not declare any groups")
	}
	return &manifest, nil
}

func loadDocumentationGroups(assets fs.FS, groupRefs []apiDocumentationManifestGroup, errorCodes map[int]struct{}) ([]gin.H, error) {
	groups := make([]gin.H, 0, len(groupRefs))
	seenGroupIDs := make(map[string]struct{}, len(groupRefs))
	seenAssets := make(map[string]struct{}, len(groupRefs))
	seenEndpoints := make(map[string]struct{})
	for index, groupRef := range groupRefs {
		groupID := strings.TrimSpace(groupRef.ID)
		if groupID == "" {
			return nil, fmt.Errorf("documentation manifest group %d has an empty id", index)
		}
		if _, exists := seenGroupIDs[groupID]; exists {
			return nil, fmt.Errorf("documentation manifest duplicates group id %q", groupID)
		}
		seenGroupIDs[groupID] = struct{}{}

		assetPath, err := documentationGroupAssetPath(groupRef.Path)
		if err != nil {
			return nil, fmt.Errorf("documentation manifest group %q: %w", groupID, err)
		}
		if _, exists := seenAssets[assetPath]; exists {
			return nil, fmt.Errorf("documentation manifest reuses group asset %q", groupRef.Path)
		}
		seenAssets[assetPath] = struct{}{}

		group, err := loadDocumentationJSONObject(assets, assetPath)
		if err != nil {
			return nil, fmt.Errorf("load documentation group %q: %w", groupID, err)
		}
		if err := validateDocumentationGroup(group, groupID, errorCodes, seenEndpoints); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, nil
}

func loadDocumentationJSONObject(assets fs.FS, assetPath string) (gin.H, error) {
	content, err := fs.ReadFile(assets, assetPath)
	if err != nil {
		return nil, err
	}

	var object gin.H
	if err := json.Unmarshal(content, &object); err != nil {
		return nil, fmt.Errorf("decode JSON: %w", err)
	}
	if object == nil {
		return nil, fmt.Errorf("JSON value must be an object")
	}
	return object, nil
}

func documentationGroupAssetPath(asset string) (string, error) {
	if strings.Contains(asset, "\\") || !strings.HasPrefix(asset, "groups/") {
		return "", fmt.Errorf("group asset path %q must be under groups/", asset)
	}
	clean := path.Clean(asset)
	if clean != asset || clean == "groups" || !strings.HasSuffix(clean, ".json") {
		return "", fmt.Errorf("invalid group asset path %q", asset)
	}
	return "docdata/" + clean, nil
}

func validateDocumentationSharedData(shared gin.H) (map[int]struct{}, error) {
	codes, err := validateDocumentationErrorCodes(shared["error_codes"])
	if err != nil {
		return nil, err
	}
	if err := validateDocumentationHeaders(shared["headers"]); err != nil {
		return nil, err
	}
	if err := validateDocumentationSignAlgorithm(shared["sign_algorithm"]); err != nil {
		return nil, err
	}
	return codes, nil
}

func validateDocumentationErrorCodes(value any) (map[int]struct{}, error) {
	errorCodeGroups, ok := documentationList(value)
	if !ok || len(errorCodeGroups) == 0 {
		return nil, fmt.Errorf("shared documentation metadata has invalid error_codes")
	}

	codes := make(map[int]struct{})
	for index, groupValue := range errorCodeGroups {
		if err := validateDocumentationErrorCodeGroup(groupValue, index, codes); err != nil {
			return nil, err
		}
	}

	return codes, nil
}

func validateDocumentationErrorCodeGroup(value any, index int, codes map[int]struct{}) error {
	group, ok := documentationObject(value)
	if !ok || documentationString(group, "group") == "" || documentationString(group, "range") == "" {
		return fmt.Errorf("shared documentation error code group %d is incomplete", index)
	}
	entries, ok := documentationList(group["codes"])
	if !ok || len(entries) == 0 {
		return fmt.Errorf("shared documentation error code group %d has no codes", index)
	}
	for entryIndex, entryValue := range entries {
		if err := validateDocumentationErrorCodeEntry(entryValue, index, entryIndex, codes); err != nil {
			return err
		}
	}
	return nil
}

func validateDocumentationErrorCodeEntry(value any, groupIndex, entryIndex int, codes map[int]struct{}) error {
	entry, ok := documentationObject(value)
	if !ok || documentationString(entry, "message") == "" {
		return fmt.Errorf("shared documentation error code group %d entry %d is incomplete", groupIndex, entryIndex)
	}
	code, ok := documentationInteger(entry["code"])
	if !ok || code <= 0 {
		return fmt.Errorf("shared documentation error code group %d entry %d has invalid code", groupIndex, entryIndex)
	}
	if _, exists := codes[code]; exists {
		return fmt.Errorf("shared documentation duplicates error code %d", code)
	}
	codes[code] = struct{}{}
	return nil
}

func validateDocumentationHeaders(value any) error {
	headers, ok := documentationList(value)
	if !ok || len(headers) == 0 {
		return fmt.Errorf("shared documentation metadata has invalid headers")
	}
	seenHeaders := make(map[string]struct{}, len(headers))
	for index, value := range headers {
		header, ok := documentationObject(value)
		if !ok || documentationString(header, "name") == "" || documentationString(header, "desc") == "" {
			return fmt.Errorf("shared documentation header %d is incomplete", index)
		}
		name := documentationString(header, "name")
		if _, exists := seenHeaders[name]; exists {
			return fmt.Errorf("shared documentation duplicates header %q", name)
		}
		seenHeaders[name] = struct{}{}
	}
	return nil
}

func validateDocumentationSignAlgorithm(value any) error {
	signAlgorithm, ok := documentationObject(value)
	if !ok || documentationString(signAlgorithm, "name") == "" || documentationString(signAlgorithm, "example") == "" {
		return fmt.Errorf("shared documentation sign_algorithm is incomplete")
	}
	steps, ok := documentationList(signAlgorithm["steps"])
	if !ok || len(steps) == 0 {
		return fmt.Errorf("shared documentation sign_algorithm has no steps")
	}
	return nil
}

func validateDocumentationGroup(group gin.H, expectedID string, errorCodes map[int]struct{}, seenEndpoints map[string]struct{}) error {
	if documentationString(group, "id") != expectedID {
		return fmt.Errorf("documentation group %q id does not match its manifest entry", expectedID)
	}
	if documentationString(group, "name") == "" || documentationString(group, "desc") == "" {
		return fmt.Errorf("documentation group %q is incomplete", expectedID)
	}

	endpoints, ok := documentationList(group["endpoints"])
	if !ok || len(endpoints) == 0 {
		return fmt.Errorf("documentation group %q has no endpoints", expectedID)
	}
	for index, value := range endpoints {
		endpoint, ok := documentationObject(value)
		if !ok {
			return fmt.Errorf("documentation group %q endpoint %d is not an object", expectedID, index)
		}
		if err := validateDocumentationEndpoint(endpoint, errorCodes, seenEndpoints); err != nil {
			return fmt.Errorf("documentation group %q endpoint %d: %w", expectedID, index, err)
		}
	}
	return nil
}

func validateDocumentationEndpoint(endpoint gin.H, errorCodes map[int]struct{}, seenEndpoints map[string]struct{}) error {
	method := documentationString(endpoint, "method")
	pathValue := documentationString(endpoint, "path")
	if !allowedDocumentationMethod(method) || !strings.HasPrefix(pathValue, "/") {
		return fmt.Errorf("has invalid method or path")
	}
	key := method + " " + pathValue
	if _, exists := seenEndpoints[key]; exists {
		return fmt.Errorf("duplicates documented endpoint %s", key)
	}
	seenEndpoints[key] = struct{}{}

	if documentationString(endpoint, "name") == "" || documentationString(endpoint, "desc") == "" || documentationString(endpoint, "response") == "" {
		return fmt.Errorf("is incomplete")
	}
	if !json.Valid([]byte(documentationString(endpoint, "response"))) {
		return fmt.Errorf("has an invalid response example")
	}
	if _, ok := endpoint["auth"].(bool); !ok {
		return fmt.Errorf("has invalid auth metadata")
	}
	if err := validateDocumentationParams(endpoint["params"]); err != nil {
		return err
	}
	if err := validateDocumentationSchemaFields(endpoint["response_schema"]); err != nil {
		return fmt.Errorf("has invalid response schema: %w", err)
	}
	if err := validateDocumentationErrorGuidance(endpoint["error_guidance"], errorCodes); err != nil {
		return err
	}
	if err := validateDocumentationExamples(endpoint["examples"]); err != nil {
		return err
	}
	return nil
}

func validateDocumentationParams(value any) error {
	params, ok := documentationList(value)
	if !ok {
		return fmt.Errorf("has invalid params")
	}
	for index, value := range params {
		param, ok := documentationObject(value)
		if !ok || documentationString(param, "name") == "" || documentationString(param, "type") == "" || documentationString(param, "location") == "" || documentationString(param, "schema") == "" || documentationString(param, "requirement") == "" || documentationString(param, "desc") == "" || documentationString(param, "help") == "" {
			return fmt.Errorf("has incomplete parameter %d", index)
		}
		if _, ok := param["required"].(bool); !ok {
			return fmt.Errorf("has invalid required flag for parameter %q", documentationString(param, "name"))
		}
	}
	return nil
}

func validateDocumentationSchemaFields(value any) error {
	fields, ok := documentationList(value)
	if !ok || len(fields) == 0 {
		return fmt.Errorf("is empty")
	}
	for index, value := range fields {
		field, ok := documentationObject(value)
		if !ok || documentationString(field, "name") == "" || documentationString(field, "type") == "" || documentationString(field, "desc") == "" || documentationString(field, "help") == "" {
			return fmt.Errorf("field %d is incomplete", index)
		}
		if _, ok := field["required"].(bool); !ok {
			return fmt.Errorf("field %q has invalid required flag", documentationString(field, "name"))
		}
		if nested, present := field["fields"]; present {
			if err := validateDocumentationSchemaFields(nested); err != nil {
				return fmt.Errorf("field %q: %w", documentationString(field, "name"), err)
			}
		}
	}
	return nil
}

func validateDocumentationErrorGuidance(value any, errorCodes map[int]struct{}) error {
	if value == nil {
		return nil
	}
	guidance, ok := documentationList(value)
	if !ok {
		return fmt.Errorf("has invalid error guidance")
	}
	for index, value := range guidance {
		entry, ok := documentationObject(value)
		if !ok || documentationString(entry, "condition") == "" || documentationString(entry, "action") == "" {
			return fmt.Errorf("has incomplete error guidance %d", index)
		}
		code, ok := documentationInteger(entry["code"])
		if !ok || errorCodes == nil {
			return fmt.Errorf("has invalid error guidance %d", index)
		}
		if _, exists := errorCodes[code]; !exists {
			return fmt.Errorf("references undocumented error code %d", code)
		}
	}
	return nil
}

func validateDocumentationExamples(value any) error {
	if value == nil {
		return nil
	}
	examples, ok := documentationObject(value)
	if !ok {
		return fmt.Errorf("has invalid examples")
	}
	success := documentationString(examples, "success")
	failure := documentationString(examples, "failure")
	if success == "" && failure == "" {
		return nil
	}
	if success == "" || failure == "" || !json.Valid([]byte(success)) || !json.Valid([]byte(failure)) {
		return fmt.Errorf("has invalid examples")
	}
	code, ok := documentationInteger(examples["failure_code"])
	if !ok || code <= 0 {
		return fmt.Errorf("has invalid failure example code")
	}
	if request := documentationString(examples, "request"); request != "" && !json.Valid([]byte(request)) {
		return fmt.Errorf("has invalid request example")
	}
	return nil
}

func documentationObject(value any) (gin.H, bool) {
	switch typed := value.(type) {
	case gin.H:
		return typed, true
	case map[string]any:
		return gin.H(typed), true
	default:
		return nil, false
	}
}

func documentationList(value any) ([]any, bool) {
	switch typed := value.(type) {
	case []any:
		return typed, true
	case []gin.H:
		items := make([]any, len(typed))
		for index := range typed {
			items[index] = typed[index]
		}
		return items, true
	default:
		return nil, false
	}
}

func documentationString(value gin.H, key string) string {
	result, _ := value[key].(string)
	return strings.TrimSpace(result)
}

func documentationInteger(value any) (int, bool) {
	number, ok := value.(float64)
	if !ok || number != float64(int(number)) {
		return 0, false
	}
	return int(number), true
}

func allowedDocumentationMethod(method string) bool {
	return method == "GET" || method == "POST" || method == "PUT" || method == "DELETE"
}
