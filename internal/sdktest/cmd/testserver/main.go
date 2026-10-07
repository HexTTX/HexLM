// Command testserver is test tooling only: it serves the sdktest terminal server for the other
// SDKs' end-to-end tests and is never part of the product build. It prints one JSON line with
// the server URL and the published version to stdout, serves until stdin reaches EOF, then exits.
// Besides POST /term it answers /_test/... control routes that set the line up, inspect the
// session store and drive one Go SDK client, so a test can prove another SDK shares its session.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/hexlm"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/sdktest"
	"hexlm/internal/services"
)

// callTimeout bounds every Go SDK call a control route makes.
const callTimeout = 30 * time.Second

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
	s, err := sdktest.Start(sdktest.Options{})
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	c := &control{server: s}
	defer c.closeClient()
	c.routes(s.Mux)

	hello, err := json.Marshal(map[string]string{
		"url": s.URL, "software_id": sdktest.LineID, "version_id": s.Version.VersionID, "version_key": s.Version.PublicKey,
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

// control answers the /_test routes. At most one Go SDK client is open at a time.
type control struct {
	server *sdktest.Server
	mu     sync.Mutex
	client *hexlm.Client
}

func (c *control) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /_test/users", c.users)
	mux.HandleFunc("POST /_test/messages", c.messages)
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
	identity, err := services.NewIdentityService(c.server.DB).CreateEndUser(services.CreateEndUserInput{
		AppID: sdktest.LineID, Mode: models.EndUserModeAccount, UserName: in.UserName, Password: in.Password, Now: time.Now(),
	})
	if err != nil {
		reply(w, http.StatusOK, map[string]any{"end_user_id": "", "error": err.Error()})
		return
	}
	reply(w, http.StatusOK, map[string]any{"end_user_id": identity.EndUser.EndUserID, "error": ""})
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
