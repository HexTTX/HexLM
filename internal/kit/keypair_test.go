/******************************************************************************
 *  File: internal/kit/keypair_test.go
 *  Description: Unit tests for keypair module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

const keyPairTestMasterSalt = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="

func setupKeyPairStorageTest(t *testing.T) {
	t.Helper()
	previousConfig := config.ConfigData
	previousPath := config.ConfigPath
	previousPublicKey := cachedPublicKey
	previousPrivateKey := cachedPrivateKey
	tempDir := t.TempDir()
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")
	t.Setenv("HEXLM_MASTER_SALT", keyPairTestMasterSalt)
	ClearMasterKeyCache()
	cachedPublicKey = nil
	cachedPrivateKey = nil
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		config.ConfigPath = previousPath
		cachedPublicKey = previousPublicKey
		cachedPrivateKey = previousPrivateKey
		ClearMasterKeyCache()
	})
}

func writeLegacyKeyPair(t *testing.T, privateKey *rsa.PrivateKey, publicKey any) {
	t.Helper()
	privateDER := x509.MarshalPKCS1PrivateKey(privateKey)
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: plainRSAPrivateKeyPEMType, Bytes: privateDER})
	publicDER, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})
	if err := os.MkdirAll(config.GetDataDir(), 0700); err != nil {
		t.Fatalf("create data directory: %v", err)
	}
	if err := os.WriteFile(config.GetPrivateKeyPath(), privatePEM, 0600); err != nil {
		t.Fatalf("write legacy private key: %v", err)
	}
	if err := os.WriteFile(config.GetPublicKeyPath(), publicPEM, 0600); err != nil {
		t.Fatalf("write public key: %v", err)
	}
}

func TestInitKeyPairPersistsEncryptedPrivateKey(t *testing.T) {
	setupKeyPairStorageTest(t)

	if err := InitKeyPair(); err != nil {
		t.Fatalf("InitKeyPair: %v", err)
	}
	data, err := os.ReadFile(config.GetPrivateKeyPath())
	if err != nil {
		t.Fatalf("read private key: %v", err)
	}
	block, rest := pem.Decode(data)
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		t.Fatal("expected a single encrypted private key PEM block")
	}
	if block.Type != encryptedRSAPrivateKeyPEMType {
		t.Fatalf("private key PEM type = %q, want %q", block.Type, encryptedRSAPrivateKeyPEMType)
	}
	if _, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		t.Fatal("encrypted PEM body unexpectedly parsed as plaintext RSA DER")
	}

	sessionKey, appKey, err := EncryptAppKey("application-secret")
	if err != nil {
		t.Fatalf("EncryptAppKey: %v", err)
	}
	decrypted, err := DecryptAppKey(sessionKey, appKey)
	if err != nil || decrypted != "application-secret" {
		t.Fatalf("encrypted key round trip = %q, %v", decrypted, err)
	}
}

func TestInitKeyPairPublishesConfiguredPairTogether(t *testing.T) {
	setupKeyPairStorageTest(t)

	if err := InitKeyPair(); err != nil {
		t.Fatalf("InitKeyPair: %v", err)
	}
	privateKey, publicKey, _, err := loadKeyPairFiles(config.GetPrivateKeyPath(), config.GetPublicKeyPath())
	if err != nil {
		t.Fatalf("load configured key pair: %v", err)
	}
	if privateKey.PublicKey.N.Cmp(publicKey.N) != 0 || privateKey.PublicKey.E != publicKey.E {
		t.Fatal("configured key files are not a matching pair")
	}
}

func TestInitKeyPairMigratesLegacyPrivateKeyAfterPairValidation(t *testing.T) {
	setupKeyPairStorageTest(t)
	privateKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	writeLegacyKeyPair(t, privateKey, &privateKey.PublicKey)

	if err := InitKeyPair(); err != nil {
		t.Fatalf("InitKeyPair legacy migration: %v", err)
	}
	data, err := os.ReadFile(config.GetPrivateKeyPath())
	if err != nil {
		t.Fatalf("read migrated private key: %v", err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != encryptedRSAPrivateKeyPEMType {
		t.Fatalf("legacy private key was not migrated to %q", encryptedRSAPrivateKeyPEMType)
	}
}

func TestInitKeyPairRejectsWrongTypeAndMismatchedPublicKeys(t *testing.T) {
	t.Run("non-RSA public key", func(t *testing.T) {
		setupKeyPairStorageTest(t)
		privateKey, err := rsa.GenerateKey(rand.Reader, 1024)
		if err != nil {
			t.Fatalf("generate RSA key: %v", err)
		}
		ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatalf("generate ECDSA key: %v", err)
		}
		writeLegacyKeyPair(t, privateKey, &ecdsaKey.PublicKey)
		if err := InitKeyPair(); err == nil || !strings.Contains(err.Error(), "not RSA") {
			t.Fatalf("InitKeyPair error = %v, want non-RSA rejection", err)
		}
	})

	t.Run("mismatched RSA public key", func(t *testing.T) {
		setupKeyPairStorageTest(t)
		privateKey, err := rsa.GenerateKey(rand.Reader, 1024)
		if err != nil {
			t.Fatalf("generate private RSA key: %v", err)
		}
		otherKey, err := rsa.GenerateKey(rand.Reader, 1024)
		if err != nil {
			t.Fatalf("generate public RSA key: %v", err)
		}
		writeLegacyKeyPair(t, privateKey, &otherKey.PublicKey)
		if err := InitKeyPair(); err == nil || !strings.Contains(err.Error(), "do not match") {
			t.Fatalf("InitKeyPair error = %v, want mismatch rejection", err)
		}
	})
}

func TestEncryptAppKeyWithKeyRejectsNilPrivateKey(t *testing.T) {
	if _, _, err := EncryptAppKeyWithKey("application-secret", nil); err == nil {
		t.Fatal("expected nil private key to be rejected")
	}
}

func TestKeyPairHelperWrappersPreserveConfiguredKeyMaterial(t *testing.T) {
	setupKeyPairStorageTest(t)
	require.False(t, KeyPairExists())
	require.NoError(t, InitKeyPair())
	require.True(t, KeyPairExists())

	privateKey, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)

	sessionKey, encryptedPrimary, err := EncryptAppKeyWithKey("primary-secret", privateKey)
	require.NoError(t, err)
	primary, err := DecryptAppKeyWithKey(sessionKey, encryptedPrimary, privateKey)
	require.NoError(t, err)
	require.Equal(t, "primary-secret", primary)

	encryptedSecondary, err := EncryptAppKeyWithSessionKeyAndKey("secondary-secret", sessionKey, privateKey)
	require.NoError(t, err)
	secondary, err := DecryptAppKeyWithKey(sessionKey, encryptedSecondary, privateKey)
	require.NoError(t, err)
	require.Equal(t, "secondary-secret", secondary)

	configuredSessionKey, _, err := EncryptAppKey("configured-primary")
	require.NoError(t, err)
	require.NoError(t, ReloadKeyPair())
	encryptedCached, err := EncryptAppKeyWithSessionKey("cached-secret", configuredSessionKey)
	require.NoError(t, err)
	cached, err := DecryptAppKey(configuredSessionKey, encryptedCached)
	require.NoError(t, err)
	require.Equal(t, "cached-secret", cached)
}
