package biztime

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestToBizTimePreservesHistoricalShanghaiRules(t *testing.T) {
	// Shanghai observed daylight saving time during this historical period.
	instant := time.Date(1987, 6, 1, 0, 0, 0, 0, time.UTC)

	converted := ToBizTime(instant)

	require.Equal(t, "Asia/Shanghai", converted.Location().String())
	require.Equal(t, 9, converted.Hour())
}
