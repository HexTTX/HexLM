package termauth

import (
	"crypto/sha256"
	"encoding/base64"
	"math"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termserver"

	"google.golang.org/protobuf/proto"
)

var timeTiers = map[string]termv1.TimeTier{
	models.TimeTierCustom: termv1.TimeTier_TIME_TIER_CUSTOM,
	models.TimeTierDays:   termv1.TimeTier_TIME_TIER_DAYS,
	models.TimeTierWeek:   termv1.TimeTier_TIME_TIER_WEEK,
	models.TimeTierMonth:  termv1.TimeTier_TIME_TIER_MONTH,
	models.TimeTierSeason: termv1.TimeTier_TIME_TIER_SEASON,
	models.TimeTierYear:   termv1.TimeTier_TIME_TIER_YEAR,
	models.TimeTierLife:   termv1.TimeTier_TIME_TIER_LIFE,
}

// Snapshot turns what an identity holds into the rights snapshot its terminal displays. Only the
// half that fits the line's billing is filled, and the level only on a line that keeps user levels;
// the gap to the next level is left out at the top level.
func Snapshot(rights *services.TerminalRights) *termv1.RightsSnapshot {
	out := &termv1.RightsSnapshot{FeatCodes: rights.FeatCodes}
	if rights.TimeBilled {
		if tier, ok := timeTiers[rights.ActiveTier]; ok {
			out.ActiveTier = tier.Enum()
		}
		if rights.ExpiresAt != nil {
			out.ExpiresAt = proto.Uint64(termserver.UnixMilli(*rights.ExpiresAt))
		}
		out.TimeValid = proto.Bool(rights.TimeValid)
		if rights.FreezeUntil != nil {
			out.FreezeUntil = proto.Uint64(termserver.UnixMilli(*rights.FreezeUntil))
		}
	} else {
		out.CoinBalance = proto.Int64(rights.CoinBalance)
	}
	if rights.Personal && rights.LevelsOn {
		level := min(max(rights.Level, 0), math.MaxInt32)
		out.Level = proto.Int32(int32(level)) // #nosec G115 -- clamped above
		out.LevelPoints = proto.Int64(rights.LevelPoints)
		if rights.NextLevelGap != nil {
			out.NextLevelGap = proto.Int64(*rights.NextLevelGap)
		}
	}
	if rights.EditionCode != "" {
		out.ActiveEdition, out.EditionName = proto.String(rights.EditionCode), proto.String(rights.EditionName)
	}
	return out
}

// RightsDigest identifies a rights snapshot by its content, so a session can tell whether its
// terminal already holds the snapshot worked out now. Equal snapshots always give equal digests;
// one that cannot be encoded cannot be sent either, and gets none.
func RightsDigest(snapshot *termv1.RightsSnapshot) string {
	encoded, err := proto.MarshalOptions{Deterministic: true}.Marshal(snapshot)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return base64.RawStdEncoding.EncodeToString(sum[:])
}
