package services

import "strings"

// isUniqueViolationOn reports whether err is a unique-key violation of the named index. SQLite
// names the columns rather than the index, so column is the last column of that index.
//
//	SQLite:   UNIQUE constraint failed: credentials.app_id, credentials.user_name
//	MySQL:    Duplicate entry 'a-b' for key 'credentials.idx_credentials_app_user_name'
//	Postgres: duplicate key value violates unique constraint "idx_credentials_app_user_name"
func isUniqueViolationOn(err error, table, index, column string) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	if strings.Contains(text, "UNIQUE constraint failed") {
		return strings.Contains(text, table+"."+column)
	}
	lower := strings.ToLower(text)
	if strings.Contains(lower, "duplicate entry") || strings.Contains(lower, "duplicate key value") {
		return strings.Contains(text, index)
	}
	return false
}
