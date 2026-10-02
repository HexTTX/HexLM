package termauth

import (
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func TestTheSnapshotNamesTheEditionInEffect(t *testing.T) {
	snapshot := Snapshot(&services.TerminalRights{TimeBilled: true, ActiveTier: models.TimeTierMonth, EditionCode: "pro", EditionName: "专业版"})
	require.Equal(t, "pro", snapshot.GetActiveEdition())
	require.Equal(t, "专业版", snapshot.GetEditionName())

	main := Snapshot(&services.TerminalRights{TimeBilled: true, ActiveTier: models.TimeTierMonth})
	require.Nil(t, main.ActiveEdition, "the main line carries no edition")
	require.Nil(t, main.EditionName)
}
