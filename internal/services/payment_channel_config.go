package services

import (
	"encoding/json"
	"strings"
)

// MaskPaymentChannelConfig prepares payment configuration for management API responses.
func MaskPaymentChannelConfig(config string) string {
	if strings.TrimSpace(config) == "" {
		return "{}"
	}

	var data map[string]interface{}
	if err := json.Unmarshal([]byte(config), &data); err != nil || data == nil {
		return "{}"
	}
	for key, value := range data {
		data[key] = maskPaymentChannelConfigValue(value, isPaymentChannelConfigSecretKey(key))
	}

	masked, err := json.Marshal(data)
	if err != nil {
		return "{}"
	}
	return string(masked)
}

func mergePaymentChannelConfig(current, incoming string) string {
	var currentData map[string]interface{}
	if err := json.Unmarshal([]byte(current), &currentData); err != nil || currentData == nil {
		currentData = map[string]interface{}{}
	}

	var incomingData map[string]interface{}
	if err := json.Unmarshal([]byte(incoming), &incomingData); err != nil || incomingData == nil {
		return incoming
	}

	merged, err := json.Marshal(mergePaymentChannelConfigValue(currentData, incomingData, false))
	if err != nil {
		return incoming
	}
	return string(merged)
}

func maskPaymentChannelConfigValue(value interface{}, sensitive bool) interface{} {
	switch typed := value.(type) {
	case string:
		if sensitive {
			return maskSecretValue(typed)
		}
		return typed
	case map[string]interface{}:
		masked := make(map[string]interface{}, len(typed))
		for key, nestedValue := range typed {
			masked[key] = maskPaymentChannelConfigValue(nestedValue, sensitive || isPaymentChannelConfigSecretKey(key))
		}
		return masked
	case []interface{}:
		masked := make([]interface{}, len(typed))
		for index, nestedValue := range typed {
			masked[index] = maskPaymentChannelConfigValue(nestedValue, sensitive)
		}
		return masked
	default:
		return value
	}
}

func mergePaymentChannelConfigValue(current, incoming interface{}, sensitive bool) interface{} {
	switch incomingValue := incoming.(type) {
	case string:
		if sensitive && isPaymentChannelMaskedPlaceholder(current, incomingValue) {
			return current
		}
		return incomingValue
	case map[string]interface{}:
		currentMap, _ := current.(map[string]interface{})
		merged := make(map[string]interface{}, len(incomingValue))
		for key, nestedIncoming := range incomingValue {
			merged[key] = mergePaymentChannelConfigValue(currentMap[key], nestedIncoming, sensitive || isPaymentChannelConfigSecretKey(key))
		}
		return merged
	case []interface{}:
		currentValues, _ := current.([]interface{})
		merged := make([]interface{}, len(incomingValue))
		for index, nestedIncoming := range incomingValue {
			var nestedCurrent interface{}
			if index < len(currentValues) {
				nestedCurrent = currentValues[index]
			}
			merged[index] = mergePaymentChannelConfigValue(nestedCurrent, nestedIncoming, sensitive)
		}
		return merged
	default:
		return incoming
	}
}

func isPaymentChannelMaskedPlaceholder(current interface{}, incoming string) bool {
	currentValue, ok := current.(string)
	return ok && incoming == maskSecretValue(currentValue)
}

func isPaymentChannelConfigSecretKey(key string) bool {
	normalized := strings.ToLower(strings.TrimSpace(key))
	return strings.Contains(normalized, "key") ||
		strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "password") ||
		strings.Contains(normalized, "private")
}
