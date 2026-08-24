/******************************************************************************
 *  File: api/strict_json.go
 *  Description: HTTP API handlers for strict json, with helper functions
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-20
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
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

func bindStrictJSON(c *gin.Context, target any) error {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return err
	}
	rawFields, err := validateStrictJSONObject(body, target)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return fmt.Errorf("request body must contain one JSON value")
		}
		return err
	}
	return rejectNullPointerFields(rawFields, target)
}

func validateStrictJSONObject(body []byte, target any) (map[string]json.RawMessage, error) {
	if err := rejectDuplicateJSONObjectKeys(body); err != nil {
		return nil, err
	}
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(body, &rawFields); err != nil {
		return nil, err
	}
	if rawFields == nil {
		return nil, fmt.Errorf("request body must be a JSON object")
	}

	targetType := reflect.TypeOf(target)
	if targetType == nil {
		return nil, fmt.Errorf("json: Unmarshal(nil)")
	}
	for targetType.Kind() == reflect.Pointer {
		targetType = targetType.Elem()
	}
	if targetType.Kind() != reflect.Struct {
		return rawFields, nil
	}

	allowedFields := strictJSONFieldNames(targetType)
	for jsonName := range rawFields {
		matched := false
		for allowedName := range allowedFields {
			if strings.EqualFold(jsonName, allowedName) {
				matched = true
				break
			}
		}
		if !matched {
			return nil, fmt.Errorf("unknown field %q", jsonName)
		}
	}

	return rawFields, nil
}

func rejectDuplicateJSONObjectKeys(body []byte) error {
	walker := strictJSONValueWalker{decoder: json.NewDecoder(bytes.NewReader(body))}
	if err := walker.walk(); err != nil {
		return err
	}
	if _, err := walker.decoder.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("request body must contain one JSON value")
		}
		return err
	}
	return nil
}

type strictJSONValueWalker struct {
	decoder *json.Decoder
}

func (w strictJSONValueWalker) walk() error {
	token, err := w.decoder.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		return w.walkObject()
	case '[':
		return w.walkArray()
	default:
		return nil
	}
}

func (w strictJSONValueWalker) walkObject() error {
	seen := make(map[string]struct{})
	for w.decoder.More() {
		nameToken, err := w.decoder.Token()
		if err != nil {
			return err
		}
		name := nameToken.(string)
		if _, exists := seen[name]; exists {
			return fmt.Errorf("duplicate field %q", name)
		}
		seen[name] = struct{}{}
		if err := w.walk(); err != nil {
			return err
		}
	}
	_, err := w.decoder.Token()
	return err
}

func (w strictJSONValueWalker) walkArray() error {
	for w.decoder.More() {
		if err := w.walk(); err != nil {
			return err
		}
	}
	_, err := w.decoder.Token()
	return err
}

func strictJSONFieldNames(targetType reflect.Type) map[string]struct{} {
	fields := make(map[string]struct{})
	collectStrictJSONFieldNames(fields, targetType)
	return fields
}

func collectStrictJSONFieldNames(fields map[string]struct{}, current reflect.Type) {
	for index := 0; index < current.NumField(); index++ {
		field := current.Field(index)
		if field.PkgPath != "" { // unexported
			continue
		}
		name, ignored := strictJSONFieldNameAndOptions(field)
		if ignored {
			continue
		}
		if name != "" {
			fields[name] = struct{}{}
			continue
		}
		collectEmbeddedStrictJSONFieldNames(fields, field)
	}
}

func collectEmbeddedStrictJSONFieldNames(fields map[string]struct{}, field reflect.StructField) {
	if !field.Anonymous {
		return
	}
	embedded := field.Type
	if embedded.Kind() == reflect.Pointer {
		embedded = embedded.Elem()
	}
	if embedded.Kind() == reflect.Struct {
		collectStrictJSONFieldNames(fields, embedded)
	}
}

func strictJSONFieldNameAndOptions(field reflect.StructField) (string, bool) {
	tag := field.Tag.Get("json")
	parts := strings.Split(tag, ",")
	if len(parts) > 0 && parts[0] == "-" {
		return "", true
	}
	if len(parts) > 0 && parts[0] != "" {
		return parts[0], false
	}
	if field.Anonymous {
		return "", false
	}
	return field.Name, false
}

// rejectNullPointerFields keeps partial-update DTOs from treating an explicit
// null as an omitted business field. Fields that allow null use a custom
// non-pointer wrapper, such as optionalNullableDateString.
func rejectNullPointerFields(rawFields map[string]json.RawMessage, target any) error {
	targetType := reflect.TypeOf(target)
	if targetType == nil {
		return fmt.Errorf("json: Unmarshal(nil)")
	}
	for targetType.Kind() == reflect.Pointer {
		targetType = targetType.Elem()
	}
	if targetType.Kind() != reflect.Struct {
		return nil
	}

	for index := 0; index < targetType.NumField(); index++ {
		field := targetType.Field(index)
		if field.Type.Kind() != reflect.Pointer {
			continue
		}
		jsonName := strictJSONFieldName(field)
		if jsonName == "" {
			continue
		}
		rawValue, present := rawFields[jsonName]
		if present && bytes.Equal(bytes.TrimSpace(rawValue), []byte("null")) {
			return fmt.Errorf("field %q cannot be null", jsonName)
		}
	}

	return nil
}

func strictJSONFieldName(field reflect.StructField) string {
	jsonName := strings.Split(field.Tag.Get("json"), ",")[0]
	if jsonName == "-" {
		return ""
	}
	if jsonName == "" {
		return field.Name
	}
	return jsonName
}
