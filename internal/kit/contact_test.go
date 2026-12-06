package kit

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeContactCanonicalizesEmailAndPhone(t *testing.T) {
	email, err := NormalizeContact(ContactEmail, "  Buyer.Name@EXAMPLE.com ")
	require.NoError(t, err)
	require.Equal(t, "buyer.name@example.com", email)

	phone, err := NormalizeContact(ContactPhone, " +86 (138) 0013-8000 ")
	require.NoError(t, err)
	require.Equal(t, "+8613800138000", phone)

	// With or without the country code, a mainland number is one number.
	for _, spelling := range []string{"138.0013.8000", "8613800138000", "0086 138 0013 8000"} {
		local, err := NormalizeContact(ContactPhone, spelling)
		require.NoError(t, err, spelling)
		require.Equal(t, "+8613800138000", local, spelling)
	}
	require.Equal(t, "13800138000", NationalPhone(phone))
}

func TestNormalizeContactRejectsMalformedInput(t *testing.T) {
	for _, bad := range []struct {
		kind  ContactKind
		value string
	}{
		{ContactEmail, "not-an-email"},
		{ContactEmail, ""},
		{ContactPhone, "138x0013"},
		{ContactPhone, "12345"},
		{ContactPhone, "1+3800138000"},
		{ContactPhone, "123456789012345678901"},
		// Only mainland mobile numbers: eleven digits starting with 1.
		{ContactPhone, "+1 415 555 0100"},
		{ContactPhone, "23800138000"},
		{ContactPhone, "1380013800"},
		{ContactKind("wechat"), "someone"},
	} {
		_, err := NormalizeContact(bad.kind, bad.value)
		require.ErrorIs(t, err, ErrContactInvalid, "%s %q", bad.kind, bad.value)
	}
}

func TestContactDigestIsStableAcrossSpellingsAndSeparatedByKind(t *testing.T) {
	first, err := ContactDigest(ContactEmail, "User@Example.com")
	require.NoError(t, err)
	second, err := ContactDigest(ContactEmail, " user@example.COM ")
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Regexp(t, regexp.MustCompile(`^[0-9a-f]{64}$`), first)

	phoneA, err := ContactDigest(ContactPhone, "+86 138 0013 8000")
	require.NoError(t, err)
	phoneB, err := ContactDigest(ContactPhone, "+8613800138000")
	require.NoError(t, err)
	require.Equal(t, phoneA, phoneB)
	require.NotEqual(t, first, phoneA)

	useFreshServerSecrets(t)
	rotated, err := ContactDigest(ContactEmail, "user@example.com")
	require.NoError(t, err)
	require.NotEqual(t, first, rotated, "the digest must depend on the pepper")
}

func TestSealContactProducesMatchingCiphertextAndDigest(t *testing.T) {
	ciphertext, digest, err := SealContact(ContactEmail, "User@Example.com")
	require.NoError(t, err)
	require.NotContains(t, ciphertext, "example")

	plaintext, err := OpenContact(ciphertext)
	require.NoError(t, err)
	require.Equal(t, "user@example.com", plaintext)

	expected, err := ContactDigest(ContactEmail, plaintext)
	require.NoError(t, err)
	require.Equal(t, expected, digest)

	withoutServerSecrets(t)
	_, _, err = SealContact(ContactEmail, "user@example.com")
	require.ErrorIs(t, err, ErrServerSecretsNotLoaded)
}

func TestMaskContactHidesTheMiddle(t *testing.T) {
	require.Equal(t, "bu***@example.com", MaskContact(ContactEmail, "buyer.name@example.com"))
	require.Equal(t, "138****8000", MaskContact(ContactPhone, "13800138000"))
	require.Equal(t, "138****8000", MaskContact(ContactPhone, "+8613800138000"))
	require.Equal(t, "****", MaskContact(ContactPhone, "1234567"))
}

func TestCanonicalEmailAndCanonicalContactDigestFoldAliases(t *testing.T) {
	require.Equal(t, "alice@example.com", CanonicalEmail(" Alice+promo@EXAMPLE.com "))
	require.Equal(t, "alice.smith@example.com", CanonicalEmail("Alice.Smith+tag@example.com"), "dots stay on non-Gmail domains")
	require.Equal(t, "alicesmith@gmail.com", CanonicalEmail("A.l.i.c.e.Smith+123@gmail.com"))
	require.Equal(t, "alicesmith@gmail.com", CanonicalEmail("alice.smith+tag@googlemail.com"))

	base, err := CanonicalContactDigest(ContactEmail, "alice@example.com")
	require.NoError(t, err)
	alias, err := CanonicalContactDigest(ContactEmail, "ALICE+farm99@example.com")
	require.NoError(t, err)
	require.Equal(t, base, alias)
	plain, err := ContactDigest(ContactEmail, "alice@example.com")
	require.NoError(t, err)
	require.Equal(t, plain, base)

	gmailBase, err := CanonicalContactDigest(ContactEmail, "alice@gmail.com")
	require.NoError(t, err)
	gmailDotAlias, err := CanonicalContactDigest(ContactEmail, "a.l.i.c.e+gift@googlemail.com")
	require.NoError(t, err)
	require.Equal(t, gmailBase, gmailDotAlias)

	phoneA, err := CanonicalContactDigest(ContactPhone, "138 0013 8000")
	require.NoError(t, err)
	phoneB, err := CanonicalContactDigest(ContactPhone, "+8613800138000")
	require.NoError(t, err)
	require.Equal(t, phoneA, phoneB)
}
