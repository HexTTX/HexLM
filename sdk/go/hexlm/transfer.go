package hexlm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
)

// transferTimeout bounds one file transfer, upload or download.
const transferTimeout = 5 * time.Minute

// TransferError is a hosted file transfer the server refused at the transfer endpoint.
type TransferError struct {
	HTTPStatus int
	// RetryAfter is set when the instance was full and asks to come back.
	RetryAfter time.Duration
}

func (e *TransferError) Error() string {
	return fmt.Sprintf("hexlm: transfer refused with HTTP %d", e.HTTPStatus)
}

// presign signs a transfer address for the identity's file under key.
func (c *Client) presign(ctx context.Context, key string, upload bool, size int64) (string, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_DATA_PRESIGN,
		Body: &termv1.DailyPlain_DataPresign{DataPresign: &termv1.DataPresignReq{Key: key, Upload: upload, SizeBytes: uint64(max(size, 0))}}}) // #nosec G115 -- not negative
	if err != nil {
		return "", err
	}
	address := out.GetDataPresign().GetUrl()
	if strings.HasPrefix(address, "/") {
		// The server knows no public address of its own; it is the one this client talks to.
		address = c.cfg.ServerURL + address
	}
	return address, nil
}

func (c *Client) transfer(ctx context.Context, method, address string, body io.Reader, size int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, err
	}
	if method == http.MethodPut {
		req.ContentLength = size
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &netError{err}
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		refusal := &TransferError{HTTPStatus: resp.StatusCode}
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			refusal.RetryAfter = time.Duration(seconds) * time.Second
		}
		return nil, refusal
	}
	return resp, nil
}

// Upload hosts size bytes read from body under key, replacing what the key held.
func (c *Client) Upload(ctx context.Context, key string, body io.Reader, size int64) error {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	address, err := c.presign(ctx, key, true, size)
	if err != nil {
		return err
	}
	resp, err := c.transfer(ctx, http.MethodPut, address, io.LimitReader(body, size), size)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.Body.Close()
}

// Download writes the hosted file under key to w and returns how many bytes it wrote.
func (c *Client) Download(ctx context.Context, key string, w io.Writer) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	address, err := c.presign(ctx, key, false, 0)
	if err != nil {
		return 0, err
	}
	resp, err := c.transfer(ctx, http.MethodGet, address, nil, 0)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	return io.Copy(w, resp.Body)
}

// Errors of upgrade checks.
var (
	// ErrNoCodeSignKey means the build carries no code signing key, so no upgrade can be trusted.
	ErrNoCodeSignKey = errors.New("hexlm: Config.CodeSignKey is not set")
	// ErrReleaseRejected is an upgrade whose manifest fails a check; it must not be installed.
	ErrReleaseRejected = errors.New("hexlm: the upgrade does not pass its checks")
)

// Release is an upgrade whose signed manifest passed every check.
type Release struct {
	Manifest *codesign.Manifest
	// Title and Notes are only trustworthy when the offer came with a session or a bootstrap; the
	// offer of a revoked version carries none.
	Title string
	Notes string
}

// VerifyRelease checks an offer before the host shows it: the manifest signature against the
// build's code signing key, then that it is this line, this platform, a newer version code, and
// one this build may install over.
func (c *Client) VerifyRelease(offer *termv1.ReleaseOffer) (*Release, error) {
	if c.cfg.CodeSignKey == "" {
		return nil, ErrNoCodeSignKey
	}
	key, err := codesign.ParsePublicKey(c.cfg.CodeSignKey)
	if err != nil {
		return nil, err
	}
	reject := func(why string) (*Release, error) { return nil, fmt.Errorf("%w: %s", ErrReleaseRejected, why) }
	if !codesign.Verify(key, offer.GetManifest(), offer.GetManifestSig()) {
		return reject("the manifest signature does not verify")
	}
	manifest, err := codesign.Parse(offer.GetManifest())
	if err != nil {
		return reject(err.Error())
	}
	switch {
	case !codesign.SameID(manifest.SoftwareID, c.cfg.SoftwareID):
		return reject("the manifest is for another software line")
	case c.cfg.Platform != "" && manifest.Platform != c.cfg.Platform && manifest.Platform != "all":
		return reject("the manifest is for another platform")
	case manifest.VersionCode <= c.cfg.VersionCode:
		return reject("the manifest is not newer than this build")
	case c.cfg.VersionCode < manifest.MinVersionCode:
		return reject("this build is older than the manifest installs over")
	case offer.GetLatestVersionId() != "" && !codesign.SameID(manifest.VersionID, offer.GetLatestVersionId()):
		return reject("the manifest names another version than the offer")
	}
	return &Release{Manifest: manifest, Title: offer.GetLatestTitle(), Notes: offer.GetLatestNotes()}, nil
}

// DownloadRelease fetches the package the manifest signed to path. It writes beside path while
// hashing and only renames into place when the size and digest match; a mismatch leaves nothing.
func (c *Client) DownloadRelease(ctx context.Context, release *Release, path string) error {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	resp, err := c.transfer(ctx, http.MethodGet, release.Manifest.DownloadURL, nil, 0)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	temp := path + ".part"
	file, err := os.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	digest := sha256.New()
	written, err := io.Copy(io.MultiWriter(file, digest), io.LimitReader(resp.Body, release.Manifest.SizeBytes+1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil && (written != release.Manifest.SizeBytes || hex.EncodeToString(digest.Sum(nil)) != release.Manifest.SHA256) {
		err = fmt.Errorf("%w: the package differs from its manifest", ErrReleaseRejected)
	}
	if err != nil {
		_ = os.Remove(temp)
		return err
	}
	return os.Rename(temp, path)
}
