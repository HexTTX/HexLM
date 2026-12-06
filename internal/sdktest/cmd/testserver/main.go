// Command testserver is test tooling only: it serves the sdktest terminal server for the other
// SDKs' end-to-end tests and is never part of the product build. It prints one JSON line with
// the server URL, the published version and the line's code signing key to stdout, serves until
// stdin reaches EOF, then exits. Besides POST /term it answers /_test/... control routes that set
// the line up, inspect the server, stand in for the third parties the server talks to and drive
// one Go SDK client, so a test can prove another SDK shares its session.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"github.com/HexTTX/HexLM/sdk/go/hexlm"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/sdktest"
	"hexlm/internal/services"
)

// callTimeout bounds every Go SDK call a control route makes.
const callTimeout = 30 * time.Second

// The line's platform as the server names it: the first version and every release target it.
const platform = "windows"

// graceWindow is the offline grace a hardware key sign-in gets: the default the console gives a
// line when hardware key login is turned on.
const graceWindow = 3 * 24 * time.Hour

// dataQuota is what each identity may keep in hosted files.
const dataQuota = 4 << 20

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "testserver:", err)
		os.Exit(1)
	}
}

func run() error {
	if err := sdktest.Init(); err != nil {
		return err
	}
	dataRoot, err := os.MkdirTemp("", "hexlm-testserver-data-")
	if err != nil {
		return fmt.Errorf("make data hosting root: %w", err)
	}
	defer func() { _ = os.RemoveAll(dataRoot) }()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate code signing key: %w", err)
	}
	codeSignKey := codesign.EncodePublicKey(public)
	box := &sdktest.Inbox{}
	s, err := sdktest.Start(sdktest.Options{
		HumanCheck: sdktest.FakeHuman{}, CodeDelivery: box, Platform: platform,
		App: func(a *models.App) {
			a.LoginMode = "account,card,hardkey"
			a.GraceWindowSeconds = int(graceWindow / time.Second)
			a.OAuthSignup = models.OAuthSignupFull
			a.CodeSignKey = codeSignKey
		},
	})
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	// The server's public address is its own, so the transfer addresses it signs reach it and a
	// provider would send the browser back to it.
	config.ConfigData.App.PublicBaseURL = s.URL
	if err := setUp(s, dataRoot); err != nil {
		return err
	}
	c := &control{server: s, codes: box, signKey: private, files: map[string][]byte{}}
	defer c.closeClient()
	c.routes(s.Mux)

	hello, err := json.Marshal(map[string]string{
		"url": s.URL, "software_id": sdktest.LineID, "version_id": s.Version.VersionID, "version_key": s.Version.PublicKey,
		"code_sign_key": codeSignKey, "public_base_url": config.GetAppPublicBaseURL(),
	})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s\n", hello); err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	return nil
}

// setUp gives the line an email sender, account sign-up, a wechat OAuth app and data hosting
// under dataRoot.
func setUp(s *sdktest.Server, dataRoot string) error {
	if err := s.AddSender(models.SenderChannelEmail, models.SenderProviderSMTP); err != nil {
		return fmt.Errorf("add email sender: %w", err)
	}
	if err := s.SetSignupMode(models.SignupModeAccount); err != nil {
		return fmt.Errorf("set sign-up policy: %w", err)
	}
	if err := s.AddWechatApp(); err != nil {
		return fmt.Errorf("add wechat app: %w", err)
	}
	if err := s.HostData(dataRoot, dataQuota); err != nil {
		return fmt.Errorf("host data: %w", err)
	}
	return nil
}

// control answers the /_test routes. At most one Go SDK client is open at a time.
type control struct {
	server  *sdktest.Server
	codes   *sdktest.Inbox
	signKey ed25519.PrivateKey
	mu      sync.Mutex
	client  *hexlm.Client

	filesMu sync.Mutex
	files   map[string][]byte
}

func (c *control) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /_test/users", c.users)
	mux.HandleFunc("POST /_test/messages", c.messages)
	mux.HandleFunc("POST /_test/signup_policy", c.signupPolicy)
	mux.HandleFunc("GET /_test/codes/last", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"code": c.codes.Last()})
	})
	mux.HandleFunc("POST /_test/oauth/complete", c.completeOAuth)
	mux.HandleFunc("GET /_test/telemetry", func(w http.ResponseWriter, _ *http.Request) {
		events, err := c.server.Telemetry()
		if err != nil {
			reply(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		reply(w, http.StatusOK, map[string]any{"count": events})
	})
	mux.HandleFunc("POST /_test/dogs", c.dogs)
	mux.HandleFunc("POST /_test/releases", c.releases)
	mux.HandleFunc("GET /_test/files/{name}", c.file)
	mux.HandleFunc("POST /_test/sessions/flush", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"removed": c.server.Flush(), "error": ""})
	})
	mux.HandleFunc("GET /_test/sessions", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"count": len(c.server.Sessions())})
	})
	mux.HandleFunc("GET /_test/chains", func(w http.ResponseWriter, _ *http.Request) {
		chains, err := c.server.Chains()
		if err != nil {
			reply(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		reply(w, http.StatusOK, map[string]any{"count": chains})
	})
	mux.HandleFunc("POST /_test/go/open", c.open)
	mux.HandleFunc("POST /_test/go/signin", c.signIn)
	mux.HandleFunc("POST /_test/go/resume", c.withClient(func(ctx context.Context, client *hexlm.Client) error {
		return client.Resume(ctx)
	}))
	mux.HandleFunc("POST /_test/go/fetch", c.withClient(func(ctx context.Context, client *hexlm.Client) error {
		_, err := client.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_MSG_FETCH, Body: &termv1.DailyPlain_MsgFetch{MsgFetch: &termv1.MsgFetchReq{}}})
		return err
	}))
	mux.HandleFunc("POST /_test/go/close", c.closeRoute)
	mux.HandleFunc("/_test/", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusNotFound, map[string]any{"error": "unknown route"})
	})
}

type account struct {
	UserName string `json:"user_name"`
	Password string `json:"password"`
}

func (c *control) users(w http.ResponseWriter, r *http.Request) {
	var in account
	if !decode(w, r, &in) {
		return
	}
	now := time.Now()
	identity, err := services.NewIdentityService(c.server.DB).CreateEndUser(services.CreateEndUserInput{
		AppID: sdktest.LineID, Mode: models.EndUserModeAccount, UserName: in.UserName, Password: in.Password, Now: now,
	})
	if err != nil {
		reply(w, http.StatusOK, map[string]any{"end_user_id": "", "error": err.Error()})
		return
	}
	expires := now.Add(24 * time.Hour)
	if err := c.server.DB.Model(&models.Entitlement{}).
		Where("entitlement_id = ?", identity.Entitlement.EntitlementID).
		Updates(map[string]any{"expires_at": expires, "active_tier": models.TimeTierMonth, "updated_at": now}).Error; err != nil {
		reply(w, http.StatusOK, map[string]any{"end_user_id": "", "error": err.Error()})
		return
	}
	reply(w, http.StatusOK, map[string]any{"end_user_id": identity.EndUser.EndUserID, "error": ""})
}

func (c *control) signupPolicy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode string `json:"mode"`
	}
	if !decode(w, r, &in) {
		return
	}
	reply(w, http.StatusOK, map[string]any{"error": errText(c.server.SetSignupMode(in.Mode))})
}

// oauthResults names the outcomes of the callback page.
var oauthResults = map[oauthlogin.Result]string{
	oauthlogin.ResultDone: "done", oauthlogin.ResultDenied: "denied", oauthlogin.ResultExpired: "expired", oauthlogin.ResultFailed: "failed",
}

// completeOAuth makes the wechat callback for state, with code standing for subject.
func (c *control) completeOAuth(w http.ResponseWriter, r *http.Request) {
	var in struct {
		State   string `json:"state"`
		Code    string `json:"code"`
		Subject string `json:"subject"`
	}
	if !decode(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	page := c.server.CompleteOAuth(ctx, models.OAuthIssuerWechat, in.State, in.Code, sdktest.FakeExchanger{in.Code: in.Subject})
	reply(w, http.StatusOK, map[string]any{"result": oauthResults[page.Result], "error": ""})
}

func (c *control) dogs(w http.ResponseWriter, r *http.Request) {
	var in struct {
		KeyVer    string `json:"key_ver"`
		PublicKey string `json:"public_key"`
		Serial    string `json:"serial"`
	}
	if !decode(w, r, &in) {
		return
	}
	identity, err := c.server.AddDog(in.KeyVer, in.PublicKey, in.Serial)
	if err != nil {
		reply(w, http.StatusOK, map[string]any{"end_user_id": "", "error": err.Error()})
		return
	}
	reply(w, http.StatusOK, map[string]any{"end_user_id": identity.EndUser.EndUserID, "error": ""})
}

// packageSize is the size of every package the program serves.
const packageSize = 4096

// releases publishes a newer build whose package the program serves under /_test/files.
func (c *control) releases(w http.ResponseWriter, r *http.Request) {
	var in struct {
		VersionCode int64  `json:"version_code"`
		Platform    string `json:"platform"`
	}
	if !decode(w, r, &in) {
		return
	}
	name := fmt.Sprintf("package-%d-%s.bin", in.VersionCode, in.Platform)
	pkg := make([]byte, packageSize)
	for i := range pkg {
		pkg[i] = byte((int64(i) + in.VersionCode) % 251)
	}
	version, err := c.server.PublishRelease(c.signKey, sdktest.Release{
		VersionCode: in.VersionCode, Platform: in.Platform, DownloadURL: c.server.URL + "/_test/files/" + name, Package: pkg,
	})
	if err != nil {
		reply(w, http.StatusOK, map[string]any{"version_id": "", "sha256": "", "size": 0, "error": err.Error()})
		return
	}
	c.filesMu.Lock()
	c.files[name] = pkg
	c.filesMu.Unlock()
	sum := sha256.Sum256(pkg)
	reply(w, http.StatusOK, map[string]any{"version_id": version.VersionID, "sha256": hex.EncodeToString(sum[:]), "size": len(pkg), "error": ""})
}

func (c *control) file(w http.ResponseWriter, r *http.Request) {
	c.filesMu.Lock()
	pkg, ok := c.files[r.PathValue("name")]
	c.filesMu.Unlock()
	if !ok {
		reply(w, http.StatusNotFound, map[string]any{"error": "no such file"})
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(pkg)
}

func (c *control) messages(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserName string `json:"user_name"`
		Content  string `json:"content"`
	}
	if !decode(w, r, &in) {
		return
	}
	identity, err := services.NewIdentityService(c.server.DB).FindByUserName(sdktest.LineID, in.UserName)
	if err == nil {
		err = c.server.Queue(identity.EndUser.EndUserID, in.Content)
	}
	reply(w, http.StatusOK, map[string]any{"error": errText(err)})
}

func (c *control) open(w http.ResponseWriter, r *http.Request) {
	var in struct {
		StoreDir string `json:"store_dir"`
	}
	if !decode(w, r, &in) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != nil {
		reply(w, http.StatusConflict, map[string]any{"error": "a Go client is already open"})
		return
	}
	client, err := hexlm.New(hexlm.Config{
		ServerURL: c.server.URL, SoftwareID: sdktest.LineID, VersionID: c.server.Version.VersionID, VersionKey: c.server.Version.PublicKey,
		StoreDir: in.StoreDir, StartJitter: -1,
	})
	if err != nil {
		reply(w, http.StatusOK, map[string]any{"device_id": "", "error": err.Error()})
		return
	}
	c.client = client
	reply(w, http.StatusOK, map[string]any{"device_id": client.DeviceID(), "error": ""})
}

func (c *control) signIn(w http.ResponseWriter, r *http.Request) {
	var in account
	if !decode(w, r, &in) {
		return
	}
	c.withClient(func(ctx context.Context, client *hexlm.Client) error {
		return client.SignIn(ctx, &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{
			Account: &termv1.AccountIdentity{UserName: in.UserName, UserPass: in.Password}}})
	})(w, r)
}

// withClient runs one call on the open Go client, holding it so close cannot race the call.
func (c *control) withClient(call func(context.Context, *hexlm.Client) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.client == nil {
			reply(w, http.StatusConflict, map[string]any{"error": "no Go client is open"})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		reply(w, http.StatusOK, map[string]any{"error": errText(call(ctx, c.client))})
	}
}

func (c *control) closeRoute(w http.ResponseWriter, _ *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client == nil {
		reply(w, http.StatusConflict, map[string]any{"error": "no Go client is open"})
		return
	}
	err := c.client.Close()
	c.client = nil
	reply(w, http.StatusOK, map[string]any{"error": errText(err)})
}

// closeClient closes a client the test left open when the server stops.
func (c *control) closeClient() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != nil {
		_ = c.client.Close()
		c.client = nil
	}
}

// decode reads one JSON body; a malformed one gets 400.
func decode(w http.ResponseWriter, r *http.Request, dest any) bool {
	if err := json.NewDecoder(r.Body).Decode(dest); err != nil {
		reply(w, http.StatusBadRequest, map[string]any{"error": "malformed body: " + err.Error()})
		return false
	}
	return true
}

func reply(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
