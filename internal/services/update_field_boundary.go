package services

import (
	"fmt"
)

// ErrUnsupportedUpdateField prevents untrusted maps from changing ownership or
// server-maintained columns through a partial-update service method.
var ErrUnsupportedUpdateField = fmt.Errorf("unsupported update field")

func allowUpdateFields(updates map[string]interface{}, allowed ...string) (map[string]interface{}, error) {
	allowedFields := make(map[string]struct{}, len(allowed))
	for _, field := range allowed {
		allowedFields[field] = struct{}{}
	}
	filtered := make(map[string]interface{}, len(updates))
	for field, value := range updates {
		if _, ok := allowedFields[field]; !ok {
			return nil, fmt.Errorf("%w: %s", ErrUnsupportedUpdateField, field)
		}
		filtered[field] = value
	}
	return filtered, nil
}
