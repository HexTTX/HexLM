package hexlm

import (
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// defaultDir is %LOCALAPPDATA%\HexLM\<software line>.
func defaultDir(softwareID string) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "HexLM", softwareID), nil
}

// newFileStore seals the chain with DPAPI for the current user, the software line as entropy, so
// only this user on this machine can open it.
func newFileStore(dir, softwareID string) Store {
	entropy := []byte("hexlm/chain/v1\x00" + softwareID)
	return &fileStore{
		path: filepath.Join(dir, "chain.bin"),
		seal: func(plain []byte) ([]byte, error) { return dpapi(plain, entropy, true) },
		open: func(sealed []byte) ([]byte, error) { return dpapi(sealed, entropy, false) },
	}
}

func dpapi(in, entropy []byte, protect bool) ([]byte, error) {
	if len(in) == 0 {
		return nil, nil
	}
	input := windows.DataBlob{Size: uint32(len(in)), Data: &in[0]}           // #nosec G115 -- a chain is small
	extra := windows.DataBlob{Size: uint32(len(entropy)), Data: &entropy[0]} // #nosec G115
	var output windows.DataBlob
	var err error
	if protect {
		err = windows.CryptProtectData(&input, nil, &extra, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	} else {
		err = windows.CryptUnprotectData(&input, nil, &extra, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(output.Data))) }()
	out := make([]byte, output.Size)
	copy(out, unsafe.Slice(output.Data, output.Size))
	if !protect {
		clear(unsafe.Slice(output.Data, output.Size))
	}
	return out, nil
}
