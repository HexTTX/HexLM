// Package oidctest runs a small OpenID Connect provider over TLS for tests: discovery, keys and a
// token endpoint that answers codes the test registered.
package oidctest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Grant is what one registered code redeems for.
type Grant struct {
	Subject   string
	Name      string
	Username  string
	Nonce     string
	Challenge string
	// Audience overrides the client ID in the token, to test a token issued to someone else.
	Audience string
	// Issuer overrides the issuer in the token.
	Issuer string
}

// Provider is the fake provider. Its issuer is the server's https address.
type Provider struct {
	Server       *httptest.Server
	ClientID     string
	ClientSecret string
	// PostOnly makes discovery list client_secret_post only.
	PostOnly bool
	// TrailingSlash makes discovery and minted ID tokens carry a trailing slash on issuer (e.g. Auth0).
	TrailingSlash bool

	key   *ecdsa.PrivateKey
	kid   string
	mu    sync.Mutex
	codes map[string]Grant
	// TokenCalls counts token requests; KeyCalls counts key set reads.
	TokenCalls int
	KeyCalls   int
}

// New starts a provider; the test closes it at cleanup.
func New(t testing.TB, clientID, clientSecret string) *Provider {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p := &Provider{ClientID: clientID, ClientSecret: clientSecret, key: key, kid: "k1", codes: map[string]Grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("/keys", p.keys)
	mux.HandleFunc("/token", p.token)
	p.Server = httptest.NewTLSServer(mux)
	t.Cleanup(p.Server.Close)
	return p
}

// Issuer is the provider's issuer address.
func (p *Provider) Issuer() string { return p.Server.URL }

// Client is an HTTP client that trusts the provider's certificate.
func (p *Provider) Client() *http.Client { return p.Server.Client() }

// Register makes a code redeemable once for the grant.
func (p *Provider) Register(code string, grant Grant) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.codes[code] = grant
}

// Rotate replaces the signing key with a new one under a new key ID.
func (p *Provider) Rotate(t testing.TB, kid string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.key, p.kid = key, kid
	p.mu.Unlock()
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	methods := []string{"client_secret_basic", "client_secret_post"}
	if p.PostOnly {
		methods = []string{"client_secret_post"}
	}
	issuer := p.Issuer()
	if p.TrailingSlash {
		issuer += "/"
	}
	writeJSON(w, map[string]any{
		"issuer": issuer, "authorization_endpoint": p.Issuer() + "/authorize", "token_endpoint": p.Issuer() + "/token",
		"jwks_uri": p.Issuer() + "/keys", "token_endpoint_auth_methods_supported": methods,
	})
}

func (p *Provider) keys(w http.ResponseWriter, _ *http.Request) {
	p.mu.Lock()
	p.KeyCalls++
	key, kid := p.key, p.kid
	p.mu.Unlock()
	point, err := key.PublicKey.Bytes()
	if err != nil {
		http.Error(w, "key", http.StatusInternalServerError)
		return
	}
	encode := func(raw []byte) string { return base64.RawURLEncoding.EncodeToString(raw) }
	writeJSON(w, map[string]any{"keys": []map[string]string{{
		"kty": "EC", "crv": "P-256", "kid": kid, "use": "sig", "x": encode(point[1:33]), "y": encode(point[33:]),
	}}})
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.TokenCalls++
	p.mu.Unlock()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	id, secret, basic := r.BasicAuth()
	if !basic {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != p.ClientID || secret != p.ClientSecret || (basic && p.PostOnly) {
		http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
		return
	}
	p.mu.Lock()
	grant, ok := p.codes[r.PostForm.Get("code")]
	delete(p.codes, r.PostForm.Get("code"))
	key, kid := p.key, p.kid
	p.mu.Unlock()
	if !ok || r.PostForm.Get("grant_type") != "authorization_code" {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	if grant.Challenge != "" {
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != grant.Challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
	}
	audience, issuer := p.ClientID, p.Issuer()
	if p.TrailingSlash {
		issuer += "/"
	}
	if grant.Audience != "" {
		audience = grant.Audience
	}
	if grant.Issuer != "" {
		issuer = grant.Issuer
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": issuer, "aud": audience, "sub": grant.Subject, "nonce": grant.Nonce, "name": grant.Name,
		"preferred_username": grant.Username, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	})
	token.Header["kid"] = kid
	signed, err := token.SignedString(key)
	if err != nil {
		http.Error(w, "sign", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"access_token": "at", "token_type": "Bearer", "id_token": signed})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
