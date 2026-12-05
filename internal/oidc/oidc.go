// Package oidc signs enterprise members in through their organization's OpenID Connect provider:
// it reads the provider's discovery document, trades an authorization code for tokens and checks
// the ID token against the provider's keys. Discovery and keys are kept in the process for an
// hour; a token signed with a key not seen yet fetches the keys again, at most once a minute.
package oidc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// cacheTTL is how long discovery and keys are kept.
	cacheTTL = time.Hour
	// refetchGap is how often unknown key IDs may fetch the keys again.
	refetchGap = time.Minute
	// maxBody bounds how much of a provider answer is read.
	maxBody = 256 << 10
	// leeway allows for clocks that disagree a little.
	leeway = time.Minute
)

// Errors of a sign-in. ErrUnreachable means the provider could not be reached or failed on its
// side; ErrRefused that it answered and said no, or answered something that does not check out.
var (
	ErrIssuerInvalid = errors.New("issuer must be an https address without query or fragment")
	ErrUnreachable   = errors.New("identity provider unreachable")
	ErrRefused       = errors.New("identity provider refused the sign-in")
)

// NormalizeIssuer checks an issuer address and drops a trailing slash.
func NormalizeIssuer(raw string) (string, error) {
	issuer := strings.TrimRight(strings.TrimSpace(raw), "/")
	parsed, err := url.Parse(issuer)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return "", ErrIssuerInvalid
	}
	return issuer, nil
}

// Discovery is what the client reads from a provider's discovery document.
type Discovery struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	TokenAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
}

type cachedDiscovery struct {
	doc     Discovery
	fetched time.Time
}

type cachedKeys struct {
	keys    map[string]any
	fetched time.Time
}

// Client talks to providers through one HTTP client, which the caller makes refuse private
// addresses and redirects.
//
// Concurrency: Safe for concurrent use.
type Client struct {
	http *http.Client
	now  func() time.Time

	mu          sync.Mutex
	discoveries map[string]cachedDiscovery
	keys        map[string]cachedKeys
}

// NewClient builds a client over the given HTTP client.
func NewClient(httpClient *http.Client) *Client {
	return &Client{http: httpClient, now: time.Now, discoveries: map[string]cachedDiscovery{}, keys: map[string]cachedKeys{}}
}

// WithClock replaces the clock, for tests.
func (c *Client) WithClock(now func() time.Time) *Client {
	c.now = now
	return c
}

// Discover returns the provider's discovery document. A fresh read skips the cache, as when the
// owner saves the provider. The document must name the same issuer and https endpoints.
func (c *Client) Discover(ctx context.Context, issuer string, fresh bool) (*Discovery, error) {
	now := c.now()
	if !fresh {
		c.mu.Lock()
		cached, ok := c.discoveries[issuer]
		c.mu.Unlock()
		if ok && now.Sub(cached.fetched) < cacheTTL {
			doc := cached.doc
			return &doc, nil
		}
	}
	var doc Discovery
	if err := c.getJSON(ctx, issuer+"/.well-known/openid-configuration", &doc); err != nil {
		return nil, err
	}
	if strings.TrimRight(doc.Issuer, "/") != issuer {
		return nil, fmt.Errorf("%w: discovery names issuer %q", ErrRefused, doc.Issuer)
	}
	for _, endpoint := range []string{doc.AuthorizationEndpoint, doc.TokenEndpoint, doc.JWKSURI} {
		if parsed, err := url.Parse(endpoint); err != nil || parsed.Scheme != "https" || parsed.Host == "" {
			return nil, fmt.Errorf("%w: discovery endpoint %q is not https", ErrRefused, endpoint)
		}
	}
	c.mu.Lock()
	c.discoveries[issuer] = cachedDiscovery{doc: doc, fetched: now}
	c.mu.Unlock()
	return &doc, nil
}

// Challenge makes a PKCE verifier and its S256 challenge, and a nonce.
func Challenge() (verifier, challenge, nonce string, err error) {
	raw := make([]byte, 64)
	if _, err = rand.Read(raw); err != nil {
		return "", "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(raw[:32])
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:]), base64.RawURLEncoding.EncodeToString(raw[32:]), nil
}

// ChallengeOf returns the S256 challenge of a verifier.
func ChallengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Exchange is one authorization code to redeem.
type Exchange struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	Code         string
	RedirectURI  string
	Verifier     string
	Nonce        string
}

// Person is who the ID token names: the subject, and the name to show, which is the token's name
// or, without one, its preferred user name.
type Person struct {
	Subject string
	Name    string
}

// Redeem trades the code for tokens and checks the ID token: signature, issuer, audience, expiry
// and nonce.
func (c *Client) Redeem(ctx context.Context, ex Exchange) (*Person, error) {
	doc, err := c.Discover(ctx, ex.Issuer, false)
	if err != nil {
		return nil, err
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {ex.Code}, "redirect_uri": {ex.RedirectURI}, "code_verifier": {ex.Verifier}}
	// client_secret_basic is the default; a provider that lists only post gets the secret in the form.
	basic := len(doc.TokenAuthMethods) == 0 || slices.Contains(doc.TokenAuthMethods, "client_secret_basic")
	if !basic {
		form.Set("client_id", ex.ClientID)
		form.Set("client_secret", ex.ClientSecret)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, doc.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	if basic {
		request.SetBasicAuth(url.QueryEscape(ex.ClientID), url.QueryEscape(ex.ClientSecret))
	}
	var tokens struct {
		IDToken string `json:"id_token"`
	}
	if err := c.do(request, &tokens); err != nil {
		return nil, err
	}
	if tokens.IDToken == "" {
		return nil, fmt.Errorf("%w: no ID token", ErrRefused)
	}
	return c.verify(ctx, doc, ex, tokens.IDToken)
}

type idClaims struct {
	jwt.RegisteredClaims
	Nonce             string `json:"nonce"`
	AuthorizedParty   string `json:"azp"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
}

func (c *Client) verify(ctx context.Context, doc *Discovery, ex Exchange, raw string) (*Person, error) {
	var claims idClaims
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384"}),
		jwt.WithIssuer(doc.Issuer), jwt.WithAudience(ex.ClientID), jwt.WithExpirationRequired(),
		jwt.WithLeeway(leeway), jwt.WithTimeFunc(c.now),
	)
	_, err := parser.ParseWithClaims(raw, &claims, func(token *jwt.Token) (any, error) {
		kid, _ := token.Header["kid"].(string)
		return c.key(ctx, doc.JWKSURI, kid)
	})
	if err != nil {
		if errors.Is(err, ErrUnreachable) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", ErrRefused, err)
	}
	if claims.Nonce == "" || claims.Nonce != ex.Nonce {
		return nil, fmt.Errorf("%w: nonce does not match", ErrRefused)
	}
	if len(claims.Audience) > 1 && claims.AuthorizedParty != ex.ClientID {
		return nil, fmt.Errorf("%w: token issued to another party", ErrRefused)
	}
	subject := strings.TrimSpace(claims.Subject)
	if subject == "" || len(subject) > 128 {
		return nil, fmt.Errorf("%w: unusable subject", ErrRefused)
	}
	name := strings.TrimSpace(claims.Name)
	if name == "" {
		name = strings.TrimSpace(claims.PreferredUsername)
	}
	if runes := []rune(name); len(runes) > 64 {
		name = string(runes[:64])
	}
	return &Person{Subject: subject, Name: name}, nil
}

// key returns the signing key a token names. Without a key ID, the only key of the set is used.
func (c *Client) key(ctx context.Context, jwksURI, kid string) (any, error) {
	now := c.now()
	c.mu.Lock()
	cached, ok := c.keys[jwksURI]
	c.mu.Unlock()
	pick := func(keys map[string]any) (any, bool) {
		if kid == "" && len(keys) == 1 {
			for _, key := range keys {
				return key, true
			}
		}
		key, found := keys[kid]
		return key, found
	}
	if ok && now.Sub(cached.fetched) < cacheTTL {
		if key, found := pick(cached.keys); found {
			return key, nil
		}
		if now.Sub(cached.fetched) < refetchGap {
			return nil, fmt.Errorf("%w: unknown key %q", ErrRefused, kid)
		}
	}
	keys, err := c.fetchKeys(ctx, jwksURI)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.keys[jwksURI] = cachedKeys{keys: keys, fetched: now}
	c.mu.Unlock()
	if key, found := pick(keys); found {
		return key, nil
	}
	return nil, fmt.Errorf("%w: unknown key %q", ErrRefused, kid)
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func (c *Client) fetchKeys(ctx context.Context, jwksURI string) (map[string]any, error) {
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := c.getJSON(ctx, jwksURI, &set); err != nil {
		return nil, err
	}
	keys := map[string]any{}
	for _, item := range set.Keys {
		if item.Use != "" && item.Use != "sig" {
			continue
		}
		if key := publicKey(item); key != nil {
			keys[item.Kid] = key
		}
	}
	return keys, nil
}

func publicKey(item jwk) any {
	decode := func(value string) *big.Int {
		raw, err := base64.RawURLEncoding.DecodeString(value)
		if err != nil || len(raw) == 0 {
			return nil
		}
		return new(big.Int).SetBytes(raw)
	}
	switch item.Kty {
	case "RSA":
		n, e := decode(item.N), decode(item.E)
		if n == nil || e == nil || !e.IsInt64() || e.Int64() < 3 || e.Int64() > 1<<31-1 {
			return nil
		}
		return &rsa.PublicKey{N: n, E: int(e.Int64())}
	case "EC":
		var curve elliptic.Curve
		size := 32
		switch item.Crv {
		case "P-256":
			curve = elliptic.P256()
		case "P-384":
			curve, size = elliptic.P384(), 48
		default:
			return nil
		}
		x, y := decode(item.X), decode(item.Y)
		if x == nil || y == nil || x.BitLen() > size*8 || y.BitLen() > size*8 {
			return nil
		}
		// The parser refuses points off the curve.
		point := append([]byte{4}, append(x.FillBytes(make([]byte, size)), y.FillBytes(make([]byte, size))...)...)
		key, err := ecdsa.ParseUncompressedPublicKey(curve, point)
		if err != nil {
			return nil
		}
		return key
	}
	return nil
}

func (c *Client) getJSON(ctx context.Context, endpoint string, dest any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrRefused, err)
	}
	request.Header.Set("Accept", "application/json")
	return c.do(request, dest)
}

// do sends a request and reads a JSON answer. Failing to connect, a timeout or a server error is
// unreachable; any other status or an unreadable body is a refusal.
func (c *Client) do(request *http.Request, dest any) error {
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	if response.StatusCode >= 500 {
		return fmt.Errorf("%w: HTTP %d", ErrUnreachable, response.StatusCode)
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP %d", ErrRefused, response.StatusCode)
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return fmt.Errorf("%w: unreadable answer", ErrRefused)
	}
	return nil
}
