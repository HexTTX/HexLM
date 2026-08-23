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
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(body, &rawFields); err != nil {
		return nil, err
	}
	if rawFields == nil {
		return nil, fmt.Errorf("request body must be a JSON object")
	}

	targetType := reflect.TypeOf(target)
	for targetType.Kind() == reflect.Pointer {
		targetType = targetType.Elem()
	}
	if targetType.Kind() != reflect.Struct {
		return rawFields, nil
	}

	allowedFields := make(map[string]struct{}, targetType.NumField())
	for index := 0; index < targetType.NumField(); index++ {
		field := targetType.Field(index)
		jsonName := strictJSONFieldName(field)
		if jsonName == "" {
			continue
		}
		allowedFields[jsonName] = struct{}{}
	}
	for jsonName := range rawFields {
		if _, allowed := allowedFields[jsonName]; !allowed {
			return nil, fmt.Errorf("unknown field %q", jsonName)
		}
	}

	return rawFields, nil
}

// rejectNullPointerFields keeps partial-update DTOs from treating an explicit
// null as an omitted business field. Fields that allow null use a custom
// non-pointer wrapper, such as optionalNullableDateString.
func rejectNullPointerFields(rawFields map[string]json.RawMessage, target any) error {
	targetType := reflect.TypeOf(target)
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
