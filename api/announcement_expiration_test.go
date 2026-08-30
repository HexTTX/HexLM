/******************************************************************************
 *  File: api/announcement_expiration_test.go
 *  Description: Unit tests for announcement_expiration
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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
