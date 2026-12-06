package sdktest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/hexlm"
	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/funcsts/funcststest"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

type memStore struct {
	mu   sync.Mutex
	data []byte
}

func (m *memStore) Load() ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data == nil {
		return nil, nil
	}
	return bytes.Clone(m.data), nil
}

func (m *memStore) Save(data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = bytes.Clone(data)
	return nil
}

func (m *memStore) Delete() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = nil
	return nil
}

type recordingDog struct {
	dog  *termclient.SoftDog
	mu   sync.Mutex
	msgs [][]byte
}

func (d *recordingDog) KeyVer() string    { return d.dog.KeyVer }
func (d *recordingDog) PublicKey() string { return d.dog.PublicKey }
func (d *recordingDog) Sign(message []byte) ([]byte, error) {
	d.mu.Lock()
	d.msgs = append(d.msgs, bytes.Clone(message))
	d.mu.Unlock()
	return d.dog.Sign(message)
}

func (d *recordingDog) firstMessage() []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.msgs) == 0 {
		return nil
	}
	return bytes.Clone(d.msgs[0])
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestP1AttestWithHostNonceAgainstRealServer(t *testing.T) {
	s := newServer(t, Options{})
	now := time.Now()
	require.NoError(t, s.DB.Create(&models.EditionBase{AppID: LineID, FeatCodes: "basic,pro"}).Error)
	alice, err := services.NewIdentityService(s.DB).CreateEndUser(services.CreateEndUserInput{
		AppID: LineID, Mode: models.EndUserModeAccount, UserName: "attest@example.com", Password: password, Now: now,
	})
	require.NoError(t, err)
	_, err = services.NewEntitlementService(s.DB).ApplyGrant(LineID, alice.EndUser.EndUserID, services.Grant{
		Kind: services.GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * 86400,
	}, now)
	require.NoError(t, err)

	signPub, _, err := termcrypto.ParsePublicKey(s.Version.PublicKey)
	require.NoError(t, err)

	cfg := s.config(t.TempDir())
	cfg.IsolateSession = true
	client, err := hexlm.New(cfg)
	require.NoError(t, err)
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, client.SignInAccount(ctx, "attest@example.com", password, hexlm.SignInOptions{}))

	bootLease, bootSig := client.LatestLease()
	require.NotEmpty(t, bootLease)
	require.True(t, termcrypto.VerifyLease(signPub, bootLease, bootSig))

	hostNonce := bytes.Repeat([]byte{0x42}, 32)
	att, err := client.Attest(ctx, hostNonce)
	require.NoError(t, err)
	require.True(t, termcrypto.VerifyLease(signPub, att.Lease, att.LeaseSig))
	require.Equal(t, termclient.WireID(LineID), att.Claims.GetSoftwareId())
	require.Equal(t, termclient.WireID(s.Version.VersionID), att.Claims.GetVersionId())
	require.Equal(t, alice.EndUser.EndUserID, att.Claims.GetEndUserId())
	require.Equal(t, hostNonce, att.Claims.GetHostNonce())
	require.Greater(t, att.Claims.GetExpiresAtMs(), uint64(time.Now().UnixMilli())) // #nosec G115 -- current time
	require.True(t, att.Claims.GetRights().GetTimeValid())
	require.Equal(t, []string{"basic", "pro"}, att.Claims.GetRights().GetFeatCodes())

	cachedLease, cachedSig := client.LatestLease()
	require.Equal(t, att.Lease, cachedLease)
	require.Equal(t, att.LeaseSig, cachedSig)
}

func TestP1DogSignedMessageV2AndGraceGrantAgainstRealServer(t *testing.T) {
	s := newServer(t, Options{App: func(a *models.App) {
		a.LoginMode = "hardkey"
		a.GraceWindowSeconds = 3600
	}})
	soft, err := termclient.NewSoftDog(termcrypto.DogKeyEd25519)
	require.NoError(t, err)
	dog := &recordingDog{dog: soft}

	identity, err := s.AddDog(soft.KeyVer, soft.PublicKey, "DOG-P1-001")
	require.NoError(t, err)
	_, err = services.NewEntitlementService(s.DB).ApplyGrant(LineID, identity.EndUser.EndUserID, services.Grant{
		Kind: services.GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * 86400,
	}, time.Now())
	require.NoError(t, err)

	signPub, _, err := termcrypto.ParsePublicKey(s.Version.PublicKey)
	require.NoError(t, err)

	store := &memStore{}
	cfg := s.config(t.TempDir())
	cfg.IsolateSession = true
	cfg.Store = store
	cfg.Dog = dog
	client, err := hexlm.New(cfg)
	require.NoError(t, err)
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, client.SignInDog(ctx, hexlm.SignInOptions{}))

	// FirstAuth must use the domain-separated DogSignedMessageV2 transcript bound to software/version IDs.
	signedMsg := dog.firstMessage()
	wantPrefix := termcrypto.DomainDogAuthV2 + termclient.WireID(LineID) + "\x00" + termclient.WireID(s.Version.VersionID) + "\x00"
	require.True(t, bytes.HasPrefix(signedMsg, []byte(wantPrefix)), "expected DogSignedMessageV2 prefix")

	readJSON := func() map[string]any {
		raw, err := store.Load()
		require.NoError(t, err)
		require.NotEmpty(t, raw)
		var m map[string]any
		require.NoError(t, json.Unmarshal(raw, &m))
		return m
	}
	writeJSON := func(m map[string]any) {
		raw, err := json.Marshal(m)
		require.NoError(t, err)
		require.NoError(t, store.Save(raw))
	}

	// Stored chain carries the server-signed GraceGrant.
	type grantFields struct {
		GraceGrant    []byte `json:"grace_grant"`
		GraceGrantSig []byte `json:"grace_grant_sig"`
	}
	loadGrant := func() (grantFields, *termv1.GraceGrant) {
		raw, err := store.Load()
		require.NoError(t, err)
		var gf grantFields
		require.NoError(t, json.Unmarshal(raw, &gf))
		require.NotEmpty(t, gf.GraceGrant)
		require.True(t, termcrypto.VerifyGraceGrant(signPub, gf.GraceGrant, gf.GraceGrantSig))
		var g termv1.GraceGrant
		require.NoError(t, proto.Unmarshal(gf.GraceGrant, &g))
		return gf, &g
	}
	origFields, origGrant := loadGrant()
	require.Equal(t, termclient.WireID(LineID), origGrant.GetSoftwareId())
	require.Equal(t, termclient.WireID(s.Version.VersionID), origGrant.GetVersionId())
	require.Equal(t, soft.PublicKey, origGrant.GetDogId())

	grace, err := client.Offline(ctx)
	require.NoError(t, err)
	require.True(t, grace.Allowed)
	require.False(t, grace.RolledBack)
	signedUntil := grace.Until

	// Tampering untrusted JSON grace_ms/anchor_ms cannot extend the signed GraceGrant window.
	tampered := readJSON()
	tampered["grace_ms"] = uint64((365 * 24 * time.Hour).Milliseconds())
	tampered["anchor_ms"] = time.Now().Add(24 * time.Hour).UnixMilli()
	writeJSON(tampered)
	graceAfterJSONTamper, err := client.Offline(ctx)
	require.NoError(t, err)
	require.True(t, graceAfterJSONTamper.Allowed)
	require.Equal(t, signedUntil, graceAfterJSONTamper.Until)

	// Tampering grace_grant_sig fails closed.
	savedRaw, err := store.Load()
	require.NoError(t, err)
	badSig := bytes.Clone(origFields.GraceGrantSig)
	badSig[0] ^= 0xff
	badMap := readJSON()
	badMap["grace_grant_sig"] = badSig
	writeJSON(badMap)
	graceAfterSigTamper, err := client.Offline(ctx)
	require.NoError(t, err)
	require.False(t, graceAfterSigTamper.Allowed)

	// Restore valid chain and wait for a real 1s heartbeat to refresh the signed GraceGrant.
	require.NoError(t, store.Save(savedRaw))
	require.Eventually(t, func() bool {
		raw, err := store.Load()
		if err != nil || len(raw) == 0 {
			return false
		}
		var gf grantFields
		if json.Unmarshal(raw, &gf) != nil || len(gf.GraceGrant) == 0 {
			return false
		}
		if !termcrypto.VerifyGraceGrant(signPub, gf.GraceGrant, gf.GraceGrantSig) {
			return false
		}
		var g termv1.GraceGrant
		if proto.Unmarshal(gf.GraceGrant, &g) != nil {
			return false
		}
		return g.GetAnchorMs() > origGrant.GetAnchorMs()
	}, 5*time.Second, 50*time.Millisecond, "heartbeat should refresh signed GraceGrant against real server")
}

func TestP1ReissueLostResponseRetryWithPersistedPendingNonceAgainstRealServer(t *testing.T) {
	// DeviceChainService records rotated keys in core's memory cache so FindByKeyID recognizes
	// stale keys during the server's idempotent reissue replay window.
	core.InitMemoryCache()
	s := newServer(t, Options{})
	_, err := services.NewIdentityService(s.DB).CreateEndUser(services.CreateEndUserInput{
		AppID: LineID, Mode: models.EndUserModeAccount, UserName: "reissue@example.com", Password: password, Now: time.Now(),
	})
	require.NoError(t, err)

	store := &memStore{}
	cfg := s.config(t.TempDir())
	cfg.IsolateSession = true
	cfg.DeviceID = "11223344556677889900aabbccddeeff"
	cfg.Store = store

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	c1, err := hexlm.New(cfg)
	require.NoError(t, err)
	require.NoError(t, c1.SignInAccount(ctx, "reissue@example.com", password, hexlm.SignInOptions{}))
	require.NoError(t, c1.Close())

	// Intercept the first ReissueReq: let the real server process and rotate the chain, then drop
	// the HTTP 200 response and cancel the context to simulate a client crash before receiving it.
	crashCtx, crashCancel := context.WithCancel(ctx)
	var dropped atomic.Bool
	crashCfg := cfg
	crashCfg.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			resp, err := http.DefaultTransport.RoundTrip(r)
			if err != nil {
				return nil, err
			}
			if !dropped.Swap(true) {
				_ = resp.Body.Close()
				crashCancel()
				return nil, errors.New("simulated connection reset after server rotated chain")
			}
			return resp, nil
		}),
	}
	cCrash, err := hexlm.New(crashCfg)
	require.NoError(t, err)
	require.Error(t, cCrash.Resume(crashCtx))
	require.NoError(t, cCrash.Close())

	// Verify pending_reissue_key_id and 16-byte pending_reissue_nonce are persisted in chain store.
	type pendingFields struct {
		KeyID               string `json:"key_id"`
		PendingReissueKeyID string `json:"pending_reissue_key_id"`
		PendingReissueNonce []byte `json:"pending_reissue_nonce"`
	}
	rawPending, err := store.Load()
	require.NoError(t, err)
	var pf pendingFields
	require.NoError(t, json.Unmarshal(rawPending, &pf))
	require.Equal(t, pf.KeyID, pf.PendingReissueKeyID)
	require.Len(t, pf.PendingReissueNonce, termwire.NonceSize)

	// A fresh client after restart reuses the persisted pending_nonce, hits the real server's
	// replay cache without revoking the chain, and clears pending fields upon success.
	cRecovered, err := hexlm.New(cfg)
	require.NoError(t, err)
	require.NoError(t, cRecovered.Resume(ctx))
	require.NoError(t, fetch(ctx, cRecovered))
	chains, err := s.Chains()
	require.NoError(t, err)
	require.EqualValues(t, 1, chains)

	rawCleared, err := store.Load()
	require.NoError(t, err)
	var cleared pendingFields
	require.NoError(t, json.Unmarshal(rawCleared, &cleared))
	require.Empty(t, cleared.PendingReissueKeyID)
	require.Empty(t, cleared.PendingReissueNonce)
	require.NotEqual(t, pf.KeyID, cleared.KeyID)
	require.NoError(t, cRecovered.Close())

	// Copying the stored chain onto a client with another DeviceID must be rejected by the real
	// server with an authenticated STATUS_REISSUE_KEY_INVALID (ErrSignInRequired).
	foreignStore := &memStore{}
	require.NoError(t, foreignStore.Save(rawCleared))
	foreignCfg := s.config(t.TempDir())
	foreignCfg.IsolateSession = true
	foreignCfg.DeviceID = "ffeeddccbbaa00998877665544332211"
	foreignCfg.Store = foreignStore
	cForeign, err := hexlm.New(foreignCfg)
	require.NoError(t, err)
	defer func() { _ = cForeign.Close() }()
	err = cForeign.Resume(ctx)
	require.ErrorIs(t, err, hexlm.ErrSignInRequired)
}

func TestP1FuncTicketCallerTokenAgainstRealServer(t *testing.T) {
	s := newServer(t, Options{})
	now := time.Now()
	require.NoError(t, s.DB.AutoMigrate(&models.FuncAccount{}, &models.FuncCredential{}))
	sts := funcststest.New(t, "s3cret-value")
	t.Cleanup(services.UseFuncSTS(sts.Client()))

	require.NoError(t, s.DB.Create(&models.EditionBase{AppID: LineID, FeatCodes: "pro,render"}).Error)
	require.NoError(t, s.DB.Create(&models.FuncCredential{
		ID: "f-p1", AppID: LineID, FunctionID: "render", Region: "cn-hangzhou",
		FunctionName: "render_pdf", RequiredFeat: "pro", CreatedAt: now, UpdatedAt: now,
	}).Error)
	_, err := services.NewFuncService(s.DB).SaveAccount(LineID, services.FuncAccountInput{
		KeyID: "LTAI5tAbCdEfGh8Q2", Secret: "s3cret-value", RoleArn: "acs:ram::1234567890:role/hexlm-fc",
	}, "owner", now)
	require.NoError(t, err)

	alice, err := services.NewIdentityService(s.DB).CreateEndUser(services.CreateEndUserInput{
		AppID: LineID, Mode: models.EndUserModeAccount, UserName: "func@example.com", Password: password, Now: now,
	})
	require.NoError(t, err)
	_, err = services.NewEntitlementService(s.DB).ApplyGrant(LineID, alice.EndUser.EndUserID, services.Grant{
		Kind: services.GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * 86400,
	}, now)
	require.NoError(t, err)

	signPub, _, err := termcrypto.ParsePublicKey(s.Version.PublicKey)
	require.NoError(t, err)

	cfg := s.config(t.TempDir())
	cfg.IsolateSession = true
	client, err := hexlm.New(cfg)
	require.NoError(t, err)
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, client.SignInAccount(ctx, "func@example.com", password, hexlm.SignInOptions{}))

	ticket, err := client.FuncTicket(ctx, "render")
	require.NoError(t, err)
	require.NotEmpty(t, ticket.GetCallerToken())
	require.NotEmpty(t, ticket.GetCallerTokenSig())
	require.True(t, termcrypto.VerifyFuncCallerToken(signPub, ticket.GetCallerToken(), ticket.GetCallerTokenSig()))
	require.False(t, termcrypto.VerifyLease(signPub, ticket.GetCallerToken(), ticket.GetCallerTokenSig()), "domain separation must reject cross-domain verification")

	var claims termv1.FuncCallerClaims
	require.NoError(t, proto.Unmarshal(ticket.GetCallerToken(), &claims))
	require.Equal(t, termclient.WireID(LineID), claims.GetSoftwareId())
	require.Equal(t, termclient.WireID(s.Version.VersionID), claims.GetVersionId())
	require.Equal(t, "render", claims.GetFunctionId())
	require.Equal(t, alice.EndUser.EndUserID, claims.GetEndUserId())
	require.Equal(t, []string{"pro", "render"}, claims.GetFeatCodes())
	require.Greater(t, claims.GetExpiresAtMs(), claims.GetIssuedAtMs())

	sessions := s.Sessions()
	require.Len(t, sessions, 1)
	require.Equal(t, sessions[0].SessionID, claims.GetSessionId())
}
