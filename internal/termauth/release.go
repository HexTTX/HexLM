package termauth

import (
	"context"
	"strings"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ReleaseFor names the newest build a terminal on version can install over it, or nil when there
// is none. A failed lookup is logged and answered with none: the terminal hears again on its next
// sign-in or check, so an offer is never worth failing the answer it rides on.
func ReleaseFor(ctx context.Context, db *gorm.DB, version *models.Version) *termv1.ReleaseOffer {
	target, err := services.NewVersionService(db).WithContext(ctx).PickRelease(version)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Warn("the newest installable build could not be looked up", zap.String("version_id", version.VersionID), zap.Error(err))
		}
		return nil
	}
	if target == nil {
		return nil
	}
	return &termv1.ReleaseOffer{
		LatestVersionId: strings.ReplaceAll(target.VersionID, "-", ""),
		DownloadUrl:     target.DownloadURL,
		Manifest:        target.Manifest,
		ManifestSig:     target.ManifestSig,
		LatestTitle:     target.Title,
		LatestNotes:     target.Notes,
	}
}

// ReleaseOffer implements termserver.Releases: the build to offer a terminal whose session ended
// because its version was revoked. A version deleted since then offers nothing.
func (b *Bootstrap) ReleaseOffer(ctx context.Context, appID, versionID string) *termv1.ReleaseOffer {
	version, err := services.NewVersionService(b.opts.DB).WithContext(ctx).GetVersion(versionID)
	if err != nil || version.AppID != appID {
		return nil
	}
	return ReleaseFor(ctx, b.opts.DB, version)
}

// withRelease puts an offer on a successful bootstrap response, which the version key signs.
func withRelease(resp *termv1.FirstAuthResp, offer *termv1.ReleaseOffer) *termv1.FirstAuthResp {
	if offer == nil {
		return resp
	}
	resp.LatestVersionId, resp.DownloadUrl = offer.GetLatestVersionId(), offer.GetDownloadUrl()
	resp.Manifest, resp.ManifestSig = offer.GetManifest(), offer.GetManifestSig()
	resp.LatestTitle, resp.LatestNotes = offer.GetLatestTitle(), offer.GetLatestNotes()
	return resp
}
