package kit

import (
	"errors"
	"testing"
)

func TestDeviceFingerprintIsStableAndSeparatesIdentifiers(t *testing.T) {
	first, err := DeviceFingerprint("machine-1")
	if err != nil {
		t.Fatal(err)
	}
	again, err := DeviceFingerprint("  machine-1 ")
	if err != nil || again != first {
		t.Fatalf("same identifier gave %q and %q (%v)", first, again, err)
	}
	other, err := DeviceFingerprint("machine-2")
	if err != nil || other == first {
		t.Fatalf("different identifiers share a fingerprint: %v", err)
	}
	contact, err := ContactDigest(ContactEmail, "machine-1@example.com")
	if err != nil || contact == first {
		t.Fatalf("device fingerprint collides with a contact digest: %v", err)
	}
	if len(first) != 64 {
		t.Fatalf("fingerprint length %d", len(first))
	}
	if _, err := DeviceFingerprint(" "); !errors.Is(err, ErrDeviceIDEmpty) {
		t.Fatalf("empty identifier: %v", err)
	}
}
