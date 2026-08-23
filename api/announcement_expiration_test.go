package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseAnnouncementExpirationAcceptsDocumentedDateTimeLocal(t *testing.T) {
	parsed, err := parseAnnouncementExpiration("2026-03-21T23:30")
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 3, 21, 23, 30, 0, 0, time.UTC), *parsed)
}

func TestParseAnnouncementExpirationRejectsInvalidValues(t *testing.T) {
	_, err := parseAnnouncementExpiration("2026-02-30T23:30")
	require.Error(t, err)
}
