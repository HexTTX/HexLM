package api

import (
	"testing"
	"time"

	"hexlm/internal/biztime"

	"github.com/stretchr/testify/require"
)

func TestOrderStatsDayStartUsesBusinessMidnight(t *testing.T) {
	now := time.Date(2026, 8, 24, 0, 30, 0, 0, biztime.GetBizLocation())

	require.Equal(t, time.Date(2026, 8, 23, 16, 0, 0, 0, time.UTC), orderStatsDayStart(now))
}
