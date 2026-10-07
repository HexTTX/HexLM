package sdktest

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/hexlm"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

const password = "Correct-Horse-9"

func TestMain(m *testing.M) {
	if err := Init(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func newServer(t *testing.T, opts Options) *Server {
	t.Helper()
	s, err := Start(opts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func (s *Server) config(dir string) hexlm.Config {
	return hexlm.Config{
		ServerURL: s.URL, SoftwareID: LineID, VersionID: s.Version.VersionID, VersionKey: s.Version.PublicKey,
		StoreDir: dir, StartJitter: -1,
	}
}

func (s *Server) queue(t *testing.T, identity *services.Identity, content string) {
	t.Helper()
	require.NoError(t, s.Queue(identity.EndUser.EndUserID, content))
}

func fetch(ctx context.Context, c *hexlm.Client) error {
	_, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_MSG_FETCH, Body: &termv1.DailyPlain_MsgFetch{MsgFetch: &termv1.MsgFetchReq{}}})
	return err
}

func TestRuntimeKeepsASessionWithTheRealServer(t *testing.T) {
	s := newServer(t, Options{})
	alice, err := services.NewIdentityService(s.DB).CreateEndUser(services.CreateEndUserInput{
		AppID: LineID, Mode: models.EndUserModeAccount, UserName: "alice@example.com", Password: password, Now: time.Now(),
	})
	require.NoError(t, err)
	s.queue(t, alice, "held before sign-in")

	dir := t.TempDir()
	cfg := s.config(dir)
	shown := make(chan hexlm.Message, 4)
	cfg.OnMessage = func(m hexlm.Message) { shown <- m }
	client, err := hexlm.New(cfg)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, client.SignIn(ctx, &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{
		Account: &termv1.AccountIdentity{UserName: "alice@example.com", UserPass: password}}}))

	waitMessage := func(want string) {
		t.Helper()
		select {
		case m := <-shown:
			require.Equal(t, want, m.Content)
		case <-time.After(10 * time.Second):
			t.Fatalf("%q never shown", want)
		}
	}
	waitMessage("held before sign-in")
	// A message queued once the first round of fetching is over reaches the idle client only
	// through the heartbeat hint, so it takes at least most of a one-second beat.
	time.Sleep(300 * time.Millisecond)
	queued := time.Now()
	s.queue(t, alice, "sent while idle")
	waitMessage("sent while idle")
	require.Greater(t, time.Since(queued), 200*time.Millisecond, "the idle message came without a heartbeat")

	// A flushed session store is rebuilt from the device chain without the password.
	require.Positive(t, s.Flush())
	require.NoError(t, fetch(ctx, client))
	chains, err := s.Chains()
	require.NoError(t, err)
	require.EqualValues(t, 1, chains, "the rebuild rotated the same chain")

	// Closing the last instance ends the session on the server at once.
	require.NoError(t, client.Close())
	require.Empty(t, s.Sessions())

	// The next start resumes from the stored chain.
	again, err := hexlm.New(s.config(dir))
	require.NoError(t, err)
	defer func() { _ = again.Close() }()
	require.NoError(t, again.Resume(ctx))
	require.NoError(t, fetch(ctx, again))
	require.Len(t, s.Sessions(), 1)
}
