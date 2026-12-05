package oidc_test

import (
	"context"
	"testing"
	"time"

	"hexlm/internal/oidc"
	"hexlm/internal/oidc/oidctest"

	"github.com/stretchr/testify/require"
)

func exchange(provider *oidctest.Provider, code, verifier, nonce string) oidc.Exchange {
	return oidc.Exchange{
		Issuer: provider.Issuer(), ClientID: provider.ClientID, ClientSecret: provider.ClientSecret,
		Code: code, RedirectURI: "https://hexlm.test/api/oauth/callback/opTEST", Verifier: verifier, Nonce: nonce,
	}
}

func TestNormalizeIssuerTakesHTTPSOnly(t *testing.T) {
	issuer, err := oidc.NormalizeIssuer(" https://sso.acme.test/realms/main/ ")
	require.NoError(t, err)
	require.Equal(t, "https://sso.acme.test/realms/main", issuer)
	for _, bad := range []string{"http://sso.acme.test", "https://sso.acme.test?x=1", "https://u:p@sso.acme.test", "sso.acme.test", ""} {
		_, err := oidc.NormalizeIssuer(bad)
		require.ErrorIs(t, err, oidc.ErrIssuerInvalid, bad)
	}
}

func TestRedeemChecksTheIDToken(t *testing.T) {
	provider := oidctest.New(t, "hexlm", "s3cret")
	client := oidc.NewClient(provider.Client())
	doc, err := client.Discover(context.Background(), provider.Issuer(), true)
	require.NoError(t, err)
	require.Equal(t, provider.Issuer()+"/authorize", doc.AuthorizationEndpoint)

	verifier, challenge, nonce, err := oidc.Challenge()
	require.NoError(t, err)
	provider.Register("good", oidctest.Grant{Subject: "u-1", Name: "张三", Username: "zhangsan", Nonce: nonce, Challenge: challenge})
	person, err := client.Redeem(context.Background(), exchange(provider, "good", verifier, nonce))
	require.NoError(t, err)
	require.Equal(t, &oidc.Person{Subject: "u-1", Name: "张三"}, person)

	// Without a name the preferred user name stands in.
	provider.Register("noname", oidctest.Grant{Subject: "u-2", Username: "lisi", Nonce: nonce})
	person, err = client.Redeem(context.Background(), exchange(provider, "noname", verifier, nonce))
	require.NoError(t, err)
	require.Equal(t, "lisi", person.Name)

	cases := map[string]oidctest.Grant{
		"wrong nonce":    {Subject: "u-1", Nonce: "other"},
		"wrong audience": {Subject: "u-1", Nonce: nonce, Audience: "someone-else"},
		"wrong issuer":   {Subject: "u-1", Nonce: nonce, Issuer: "https://evil.test"},
		"no subject":     {Nonce: nonce},
	}
	for name, grant := range cases {
		provider.Register(name, grant)
		_, err := client.Redeem(context.Background(), exchange(provider, name, verifier, nonce))
		require.ErrorIs(t, err, oidc.ErrRefused, name)
	}
	// A verifier that does not match the challenge, and a code nobody issued, are refused too.
	provider.Register("pkce", oidctest.Grant{Subject: "u-1", Nonce: nonce, Challenge: challenge})
	_, err = client.Redeem(context.Background(), exchange(provider, "pkce", "wrong-verifier", nonce))
	require.ErrorIs(t, err, oidc.ErrRefused)
	_, err = client.Redeem(context.Background(), exchange(provider, "unknown", verifier, nonce))
	require.ErrorIs(t, err, oidc.ErrRefused)
}

func TestRedeemSendsTheSecretInTheFormToPostOnlyProviders(t *testing.T) {
	provider := oidctest.New(t, "hexlm", "s3cret")
	provider.PostOnly = true
	client := oidc.NewClient(provider.Client())
	provider.Register("good", oidctest.Grant{Subject: "u-1", Nonce: "n"})
	person, err := client.Redeem(context.Background(), exchange(provider, "good", "v", "n"))
	require.NoError(t, err)
	require.Equal(t, "u-1", person.Subject)
}

func TestKeysAreFetchedAgainForANewKeyAtMostOnceAMinute(t *testing.T) {
	provider := oidctest.New(t, "hexlm", "s3cret")
	now := time.Now()
	client := oidc.NewClient(provider.Client()).WithClock(func() time.Time { return now })
	provider.Register("a", oidctest.Grant{Subject: "u-1", Nonce: "n"})
	_, err := client.Redeem(context.Background(), exchange(provider, "a", "v", "n"))
	require.NoError(t, err)
	require.Equal(t, 1, provider.KeyCalls)

	// The provider rolls its key: within the minute the unknown key is refused without a fetch.
	provider.Rotate(t, "k2")
	provider.Register("b", oidctest.Grant{Subject: "u-1", Nonce: "n"})
	_, err = client.Redeem(context.Background(), exchange(provider, "b", "v", "n"))
	require.ErrorIs(t, err, oidc.ErrRefused)
	require.Equal(t, 1, provider.KeyCalls)

	now = now.Add(2 * time.Minute)
	provider.Register("c", oidctest.Grant{Subject: "u-1", Nonce: "n"})
	_, err = client.Redeem(context.Background(), exchange(provider, "c", "v", "n"))
	require.NoError(t, err)
	require.Equal(t, 2, provider.KeyCalls)
}

func TestAnUnreachableProviderIsToldApartFromARefusal(t *testing.T) {
	provider := oidctest.New(t, "hexlm", "s3cret")
	issuer, httpClient := provider.Issuer(), provider.Client()
	provider.Server.Close()
	_, err := oidc.NewClient(httpClient).Discover(context.Background(), issuer, true)
	require.ErrorIs(t, err, oidc.ErrUnreachable)
}

func TestRedeemAcceptsDiscoveryIssuerWithTrailingSlash(t *testing.T) {
	provider := oidctest.New(t, "hexlm", "s3cret")
	provider.TrailingSlash = true
	client := oidc.NewClient(provider.Client())

	normalizedIssuer, err := oidc.NormalizeIssuer(provider.Issuer() + "/")
	require.NoError(t, err)

	verifier, challenge, nonce, err := oidc.Challenge()
	require.NoError(t, err)
	provider.Register("trailing-slash", oidctest.Grant{
		Subject: "auth0|user-1", Name: "Auth0 User", Nonce: nonce, Challenge: challenge,
	})

	ex := exchange(provider, "trailing-slash", verifier, nonce)
	ex.Issuer = normalizedIssuer
	person, err := client.Redeem(context.Background(), ex)
	require.NoError(t, err)
	require.Equal(t, &oidc.Person{Subject: "auth0|user-1", Name: "Auth0 User"}, person)
}
