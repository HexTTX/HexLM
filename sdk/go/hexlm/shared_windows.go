package hexlm

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// winArea maps a named section and pairs it with a named mutex, both in the Local\ namespace with
// an explicit owner-only DACL and Medium Integrity NO_WRITE_UP label so they belong to the current
// user's logon session and cannot be tampered with by low-integrity or foreign-user processes.
type winArea struct {
	section windows.Handle
	mutex   windows.Handle
	view    uintptr
	bytes   []byte
	ipcKey  []byte
}

func currentUserSID() (string, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		return "", fmt.Errorf("hexlm: open process token: %w", err)
	}
	defer func() { _ = token.Close() }()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("hexlm: read token user SID: %w", err)
	}
	sidStr := user.User.Sid.String()
	if sidStr == "" {
		return "", errors.New("hexlm: empty process user SID")
	}
	return sidStr, nil
}

func openArea(softwareID, _ string) (sharedArea, error) {
	sidStr, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	// Restrict both named objects to the current user SID with a Medium Integrity NO_WRITE_UP
	// label so sandboxed/low-integrity or foreign-user processes cannot open or tamper with them.
	sddl := "D:P(A;;GA;;;" + sidStr + ")S:(ML;;NW;;;ME)"
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return nil, fmt.Errorf("hexlm: build security descriptor: %w", err)
	}
	sa := &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})), // #nosec G103 -- Win32 struct size
		SecurityDescriptor: sd,
	}

	base := `Local\HexLM-` + objectName(softwareID)
	sectionName, err := windows.UTF16PtrFromString(base + "-session")
	if err != nil {
		return nil, err
	}
	mutexName, err := windows.UTF16PtrFromString(base + "-lock")
	if err != nil {
		return nil, err
	}
	section, err := windows.CreateFileMapping(windows.InvalidHandle, sa, windows.PAGE_READWRITE, 0, sharedSize, sectionName)
	if section == 0 {
		return nil, err
	}
	view, err := windows.MapViewOfFile(section, windows.FILE_MAP_WRITE, 0, 0, sharedSize)
	if err != nil {
		_ = windows.CloseHandle(section)
		return nil, err
	}
	mutex, err := windows.CreateMutex(sa, false, mutexName)
	if mutex == 0 {
		_ = windows.UnmapViewOfFile(view)
		_ = windows.CloseHandle(section)
		return nil, err
	}
	a := &winArea{
		section: section,
		mutex:   mutex,
		view:    view,
		bytes:   unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&view))), sharedSize), // #nosec G103 -- the mapped view, an address the system keeps valid until unmapped
		ipcKey:  deriveIPCKey(sidStr, softwareID),
	}
	unlock, err := a.lock(context.Background())
	if err != nil {
		_ = a.close()
		return nil, err
	}
	a.state().init()
	unlock()
	return a, nil
}

// lock waits on the named mutex in short slices so ctx can end the wait. A Windows mutex belongs
// to a thread, so the goroutine stays on its thread until it releases it. A mutex left abandoned
// by an instance that died counts as taken.
func (a *winArea) lock(ctx context.Context) (func(), error) {
	if a.mutex == 0 {
		return nil, ErrClosed
	}
	runtime.LockOSThread()
	for {
		event, err := windows.WaitForSingleObject(a.mutex, 100)
		switch event {
		case windows.WAIT_OBJECT_0, windows.WAIT_ABANDONED:
			return func() {
				_ = windows.ReleaseMutex(a.mutex)
				runtime.UnlockOSThread()
			}, nil
		case uint32(windows.WAIT_TIMEOUT):
			if ctx.Err() != nil {
				runtime.UnlockOSThread()
				return nil, ctx.Err()
			}
		default:
			runtime.UnlockOSThread()
			if err == nil {
				err = errors.New("hexlm: waiting for the instance lock failed")
			}
			return nil, err
		}
	}
}

func (a *winArea) state() sharedState {
	return sharedState{b: a.bytes, ipcKey: a.ipcKey}
}

func (a *winArea) close() error {
	var err error
	if a.view != 0 {
		err = windows.UnmapViewOfFile(a.view)
		a.view = 0
		a.bytes = nil
	}
	if a.mutex != 0 {
		_ = windows.CloseHandle(a.mutex)
		a.mutex = 0
	}
	if a.section != 0 {
		_ = windows.CloseHandle(a.section)
		a.section = 0
	}
	clear(a.ipcKey)
	a.ipcKey = nil
	return err
}
