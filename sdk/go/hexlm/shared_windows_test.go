package hexlm

import (
	"crypto/rand"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsSharedAreaHasOwnerOnlyDACLAndMediumIntegrityLabel(t *testing.T) {
	sidStr, err := currentUserSID()
	if err != nil {
		t.Fatalf("currentUserSID: %v", err)
	}
	area, err := openArea("sw-acl-"+rand.Text()[:10], t.TempDir())
	if err != nil {
		t.Fatalf("openArea: %v", err)
	}
	t.Cleanup(func() { _ = area.close() })

	wa, ok := area.(*winArea)
	if !ok {
		t.Fatalf("expected *winArea, got %T", area)
	}
	for name, handle := range map[string]windows.Handle{
		"section": wa.section,
		"mutex":   wa.mutex,
	} {
		sd, err := windows.GetSecurityInfo(
			handle,
			windows.SE_KERNEL_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.LABEL_SECURITY_INFORMATION,
		)
		if err != nil {
			t.Fatalf("GetSecurityInfo(%s): %v", name, err)
		}
		sddl := sd.String()
		if !strings.Contains(sddl, sidStr) {
			t.Fatalf("%s SDDL missing current user SID %s: %s", name, sidStr, sddl)
		}
		if !strings.Contains(sddl, "D:P(") {
			t.Fatalf("%s SDDL missing protected DACL: %s", name, sddl)
		}
		if !strings.Contains(sddl, "(ML;;NW;;;ME)") {
			t.Fatalf("%s SDDL missing Medium Integrity NO_WRITE_UP label: %s", name, sddl)
		}
	}
}
