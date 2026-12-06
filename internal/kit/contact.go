package kit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// ContactKind names the contact channel an end user registers with.
type ContactKind string

const (
	ContactEmail ContactKind = "email"
	ContactPhone ContactKind = "phone"
)

// ErrContactInvalid rejects a contact that cannot be normalized.
var ErrContactInvalid = errors.New("invalid contact")

// mainlandPrefix is the country code every stored phone number carries.
const mainlandPrefix = "+86"

// NormalizeContact returns the canonical form that both the ciphertext and the digest are made
// from. Emails are lowercased entirely: they double as login names, and two accounts differing
// only in letter case would be one person locked out of the other. Phones must be mainland China
// mobile numbers and become +86 and eleven digits, so a number typed with or without the country
// code is one number; spaces, dashes, dots and parentheses are dropped.
func NormalizeContact(kind ContactKind, value string) (string, error) {
	switch kind {
	case ContactEmail:
		normalized, err := NormalizeShopBuyerEmail(value)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrContactInvalid, err)
		}
		return strings.ToLower(normalized), nil
	case ContactPhone:
		return normalizePhone(value)
	default:
		return "", fmt.Errorf("%w: unknown kind %q", ErrContactInvalid, kind)
	}
}

func normalizePhone(value string) (string, error) {
	value = strings.TrimSpace(value)
	var builder strings.Builder
	for index, r := range value {
		switch {
		case r >= '0' && r <= '9':
			builder.WriteRune(r)
		case r == '+' && index == 0:
			builder.WriteRune(r)
		case r == ' ' || r == '-' || r == '.' || r == '(' || r == ')':
		default:
			return "", fmt.Errorf("%w: phone has unexpected character %q", ErrContactInvalid, r)
		}
	}
	phone := builder.String()
	switch {
	case strings.HasPrefix(phone, mainlandPrefix):
		phone = strings.TrimPrefix(phone, mainlandPrefix)
	case strings.HasPrefix(phone, "+"):
		return "", fmt.Errorf("%w: only mainland China numbers are taken", ErrContactInvalid)
	case len(phone) == 15 && strings.HasPrefix(phone, "0086"):
		phone = phone[4:]
	case len(phone) == 13 && strings.HasPrefix(phone, "86"):
		phone = phone[2:]
	}
	if len(phone) != 11 || phone[0] != '1' {
		return "", fmt.Errorf("%w: a phone number has 11 digits and starts with 1", ErrContactInvalid)
	}
	return mainlandPrefix + phone, nil
}

// NationalPhone returns a stored phone number without its country code, the form mainland SMS
// services take.
func NationalPhone(normalized string) string {
	return strings.TrimPrefix(normalized, mainlandPrefix)
}

// CanonicalEmail returns an alias-folded email address for anti-farming deduplication: it
// lowercases, drops "+subaddress" tags from the local part, and strips dots in the local part
// (folding googlemail.com onto gmail.com) for Gmail addresses.
func CanonicalEmail(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	local, domain, ok := strings.Cut(s, "@")
	if !ok || local == "" || domain == "" {
		return s
	}
	if plus := strings.IndexByte(local, '+'); plus >= 0 {
		local = local[:plus]
	}
	if domain == "gmail.com" || domain == "googlemail.com" {
		local = strings.ReplaceAll(local, ".", "")
		domain = "gmail.com"
	}
	return local + "@" + domain
}

// ContactDigest is the peppered fast hash that EmailDigest and PhoneDigest store. Duplicate
// checks and login lookups go through it; the ciphertext column is never indexed.
func ContactDigest(kind ContactKind, value string) (string, error) {
	normalized, err := NormalizeContact(kind, value)
	if err != nil {
		return "", err
	}
	return contactDigestNormalized(kind, normalized)
}

// CanonicalContactDigest returns the peppered digest of the canonical contact form, folding email
// subaddress aliases and Gmail dot variants onto a single digest while keeping existing phone
// normalization.
func CanonicalContactDigest(kind ContactKind, value string) (string, error) {
	normalized, err := NormalizeContact(kind, value)
	if err != nil {
		return "", err
	}
	if kind == ContactEmail {
		normalized = CanonicalEmail(normalized)
	}
	return contactDigestNormalized(kind, normalized)
}

func contactDigestNormalized(kind ContactKind, normalized string) (string, error) {
	pepper, err := passwordPepper()
	if err != nil {
		return "", err
	}
	defer zeroBytes(pepper)
	mac := hmac.New(sha256.New, pepper)
	// The kind is part of the input so an email and a phone can never share a digest.
	_, _ = mac.Write([]byte("hexlm/contact/v1/" + string(kind) + "\x00" + normalized))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// SealContact normalizes value once and returns the ciphertext and digest columns built from it.
func SealContact(kind ContactKind, value string) (ciphertext string, digest string, err error) {
	normalized, err := NormalizeContact(kind, value)
	if err != nil {
		return "", "", err
	}
	if digest, err = contactDigestNormalized(kind, normalized); err != nil {
		return "", "", err
	}
	if ciphertext, err = EncryptKey(normalized); err != nil {
		return "", "", err
	}
	return ciphertext, digest, nil
}

// OpenContact decrypts a contact column for sending codes or masked display.
func OpenContact(ciphertext string) (string, error) {
	return DecryptKey(ciphertext)
}

// MaskContact returns the form the admin console shows; the plaintext never leaves the server.
func MaskContact(kind ContactKind, plaintext string) string {
	if kind == ContactEmail {
		return MaskShopBuyerEmail(plaintext)
	}
	prefix := ""
	digits := NationalPhone(plaintext)
	if strings.HasPrefix(digits, "+") {
		prefix, digits = "+", digits[1:]
	}
	if len(digits) < 8 {
		return prefix + "****"
	}
	return prefix + digits[:3] + "****" + digits[len(digits)-4:]
}
