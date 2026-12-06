package hexlm

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Store keeps the device chain between runs. Load returns nil and no error when nothing is stored.
// The client calls it only while it holds the instance lock, so implementations need no locking
// of their own.
type Store interface {
	Load() ([]byte, error)
	Save(data []byte) error
	Delete() error
}

// chainRecord is what the store keeps: the reissue key that rebuilds the session, what kind of
// identity owns it, the offline grace anchors and signed grant, in-flight reissue replay state,
// and the last entitlement snapshot for display. Session keys are never part of it.
type chainRecord struct {
	KeyID string `json:"key_id"`
	Key   []byte `json:"key"`
	// Kind is the identity mode the chain was opened with: account, one_card, hard_key or oauth.
	Kind string `json:"kind"`
	// GraceMs is the offline window the server granted; zero allows no offline use.
	GraceMs uint64 `json:"grace_ms"`
	// AnchorMs is the server time of the last verified response, and LocalMs the local clock read
	// at the last check; both in Unix milliseconds.
	AnchorMs int64 `json:"anchor_ms"`
	LocalMs  int64 `json:"local_ms"`
	// OffsetMs is the server time minus the local time when the anchor was taken.
	OffsetMs int64 `json:"offset_ms"`
	// Rights is the last entitlement snapshot, marshaled.
	Rights []byte `json:"rights,omitempty"`
	// RolledBack latches once offline clock rollback is detected and clears on the next verified bootstrap.
	RolledBack bool `json:"rolled_back,omitempty"`
	// GraceGrant and GraceGrantSig carry the server-signed GraceGrant protobuf bytes and Ed25519 signature.
	GraceGrant    []byte `json:"grace_grant,omitempty"`
	GraceGrantSig []byte `json:"grace_grant_sig,omitempty"`
	// PendingReissueKeyID and PendingReissueNonce persist the nonce of an in-flight ReissueReq
	// before transmission so retries after a lost response or restart hit the server replay cache.
	PendingReissueKeyID string `json:"pending_reissue_key_id,omitempty"`
	PendingReissueNonce []byte `json:"pending_reissue_nonce,omitempty"`
}

const (
	chainSealMagic   = "HLMC1"
	chainKeyFilename = ".chain.key"
	chainKeySize     = 32
)

func chainSealAAD(softwareID string) []byte {
	return []byte("hexlm/chain/v1\x00" + softwareID)
}

func loadChainKey(dir string) ([]byte, error) {
	keyPath := filepath.Join(dir, chainKeyFilename)
	raw, err := os.ReadFile(keyPath) // #nosec G304 -- caller controls store directory
	if err != nil {
		return nil, err
	}
	if len(raw) != chainKeySize {
		clear(raw)
		return nil, errors.New("hexlm: chain key file has unexpected length")
	}
	return raw, nil
}

// loadOrCreateChainKey reads the per-user 32-byte sealing key beside chain.bin, creating it
// exclusively with 0600 permissions when absent.
func loadOrCreateChainKey(dir string) ([]byte, error) {
	raw, err := loadChainKey(dir)
	if err == nil {
		return raw, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	key := make([]byte, chainKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	keyPath := filepath.Join(dir, chainKeyFilename)
	file, err := os.OpenFile(keyPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 -- caller controls store directory
	if errors.Is(err, fs.ErrExist) {
		clear(key)
		return loadChainKey(dir)
	}
	if err != nil {
		clear(key)
		return nil, err
	}
	if _, err := file.Write(key); err != nil {
		_ = file.Close()
		_ = os.Remove(keyPath)
		clear(key)
		return nil, err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(keyPath)
		clear(key)
		return nil, err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(keyPath)
		clear(key)
		return nil, err
	}
	return key, nil
}

func deriveChainAESKey(rawKey []byte, softwareID, deviceID string) ([]byte, error) {
	return hkdf.Key(sha256.New, rawKey, []byte(deviceID), "hexlm/chain/v1\x00"+softwareID, chainKeySize)
}

// sealChainGCM encrypts chain bytes on non-Windows platforms as:
// "HLMC1" || 12-byte random nonce || AES-256-GCM(key, nonce, plain, "hexlm/chain/v1\x00"+softwareID).
func sealChainGCM(dir, softwareID, deviceID string, plain []byte) ([]byte, error) {
	rawKey, err := loadOrCreateChainKey(dir)
	if err != nil {
		return nil, err
	}
	defer clear(rawKey)
	aesKey, err := deriveChainAESKey(rawKey, softwareID, deviceID)
	if err != nil {
		return nil, err
	}
	defer clear(aesKey)
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(chainSealMagic)+len(nonce)+len(plain)+gcm.Overhead())
	out = append(out, chainSealMagic...)
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, plain, chainSealAAD(softwareID))
	return out, nil
}

// openChainGCM decrypts an HLMC1-sealed chain file, transparently accepting legacy plaintext JSON
// records so existing non-Windows installations upgrade without losing their device chain.
func openChainGCM(dir, softwareID, deviceID string, data []byte) ([]byte, error) {
	if !bytes.HasPrefix(data, []byte(chainSealMagic)) {
		trimmed := bytes.TrimSpace(data)
		if len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}' && json.Valid(trimmed) {
			return bytes.Clone(data), nil
		}
		return nil, errors.New("hexlm: chain file has unrecognized sealing format")
	}
	rawKey, err := loadChainKey(dir)
	if err != nil {
		return nil, err
	}
	defer clear(rawKey)
	aesKey, err := deriveChainAESKey(rawKey, softwareID, deviceID)
	if err != nil {
		return nil, err
	}
	defer clear(aesKey)
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	headerLen := len(chainSealMagic) + gcm.NonceSize()
	if len(data) < headerLen+gcm.Overhead() {
		return nil, errors.New("hexlm: sealed chain file is truncated")
	}
	nonce := data[len(chainSealMagic):headerLen]
	ciphertext := data[headerLen:]
	return gcm.Open(nil, nonce, ciphertext, chainSealAAD(softwareID))
}

func loadChain(s Store) (*chainRecord, error) {
	raw, err := s.Load()
	if err != nil || raw == nil {
		return nil, err
	}
	defer clear(raw)
	var record chainRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, err
	}
	if record.KeyID == "" || len(record.Key) == 0 {
		return nil, nil
	}
	return &record, nil
}

func saveChain(s Store, record *chainRecord) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	defer clear(raw)
	return s.Save(raw)
}

// fileStore keeps the chain in one file, sealed by the platform before it is written. seal and
// open are the platform's protection; on platforms without one they pass the bytes through.
type fileStore struct {
	path string
	seal func([]byte) ([]byte, error)
	open func([]byte) ([]byte, error)
}

func (f *fileStore) Load() ([]byte, error) {
	sealed, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return f.open(sealed)
}

// createExclusiveTemp allocates a uniquely named sibling file with O_CREATE|O_EXCL so a
// pre-planted symlink or fixed temp filename cannot hijack the write target.
func createExclusiveTemp(prefix string) (*os.File, string, error) {
	var suffix [8]byte
	for range 16 {
		if _, err := rand.Read(suffix[:]); err != nil {
			return nil, "", err
		}
		name := prefix + hex.EncodeToString(suffix[:])
		file, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 -- caller controls target directory
		if err == nil {
			return file, name, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, "", err
		}
	}
	return nil, "", fmt.Errorf("hexlm: could not allocate temporary file for %s", prefix)
}

// Save writes beside the file and renames over it, so a crash never leaves half a chain.
func (f *fileStore) Save(data []byte) error {
	sealed, err := f.seal(data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return err
	}
	file, temp, err := createExclusiveTemp(f.path + ".tmp.")
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(temp)
		}
	}()
	if _, err := file.Write(sealed); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp, f.path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (f *fileStore) Delete() error {
	err := os.Remove(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
