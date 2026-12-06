package hexlm

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

const kfFlagDontVerify = 0x00004000

var (
	folderIDLocalAppData = windows.GUID{
		Data1: 0xF1B32785,
		Data2: 0x6FBA,
		Data3: 0x4FCF,
		Data4: [8]byte{0x9D, 0x55, 0x7B, 0x8E, 0x7F, 0x15, 0x70, 0x91},
	}
	modShell32               = windows.NewLazySystemDLL("shell32.dll")
	procSHGetKnownFolderPath = modShell32.NewProc("SHGetKnownFolderPath")
	modOle32                 = windows.NewLazySystemDLL("ole32.dll")
	procCoTaskMemFree        = modOle32.NewProc("CoTaskMemFree")
)

func localAppDataDir() (string, error) {
	var rawPath *uint16
	hr, _, _ := procSHGetKnownFolderPath.Call(
		uintptr(unsafe.Pointer(&folderIDLocalAppData)),
		uintptr(kfFlagDontVerify),
		0,
		uintptr(unsafe.Pointer(&rawPath)),
	)
	if hr != 0 || rawPath == nil {
		if rawPath != nil {
			_, _, _ = procCoTaskMemFree.Call(uintptr(unsafe.Pointer(rawPath)))
		}
		return "", fmt.Errorf("SHGetKnownFolderPath failed with HRESULT 0x%x", hr)
	}
	defer func() { _, _, _ = procCoTaskMemFree.Call(uintptr(unsafe.Pointer(rawPath))) }()
	dir := windows.UTF16PtrToString(rawPath)
	if dir == "" {
		return "", errors.New("SHGetKnownFolderPath returned empty path")
	}
	return dir, nil
}

// defaultDir is <LocalAppData>\HexLM\<software line>, resolved via SHGetKnownFolderPath so an
// untrusted %LOCALAPPDATA% environment variable cannot redirect the chain store.
func defaultDir(softwareID string) (string, error) {
	base, err := localAppDataDir()
	if err != nil {
		base, err = os.UserCacheDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(base, "HexLM", softwareID), nil
}

// newFileStore seals the chain with DPAPI for the current user, the software line as entropy, so
// only this user on this machine can open it.
func newFileStore(dir, softwareID, _ string) Store {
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
