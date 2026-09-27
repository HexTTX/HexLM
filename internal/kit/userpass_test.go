package kit

import (
	"errors"
	"strings"
	"testing"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

// useFastKdf keeps Argon2id cheap in tests while exercising the same code path.
func useFastKdf(t *testing.T, memoryMiB, passes int) {
	t.Helper()
	previous := config.ConfigData
	cfg := config.DefaultConfig()
	cfg.Password.KdfMemory = memoryMiB
	cfg.Password.KdfTime = passes
	config.ConfigData = cfg
	t.Cleanup(func() { config.ConfigData = previous })
}

func TestHashUserPassWritesPHCStringWithConfiguredParameters(t *testing.T) {
	useFastKdf(t, 8, 1)
	encoded, err := HashUserPass("Correct-Horse-9")
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(encoded, "$argon2id$v=19$m=8192,t=1,p=1$"), encoded)
	require.NotContains(t, encoded, "Correct-Horse-9")

	again, err := HashUserPass("Correct-Horse-9")
	require.NoError(t, err)
	require.NotEqual(t, encoded, again, "each hash must use its own salt")
}

func TestVerifyUserPassMatchesOnlyTheRightPassword(t *testing.T) {
	useFastKdf(t, 8, 1)
	encoded, err := HashUserPass("Correct-Horse-9")
	require.NoError(t, err)

	ok, needsRehash, err := VerifyUserPass(encoded, "Correct-Horse-9")
	require.NoError(t, err)
	require.True(t, ok)
	require.False(t, needsRehash)

	ok, _, err = VerifyUserPass(encoded, "correct-horse-9")
	require.NoError(t, err)
	require.False(t, ok)
}

func TestVerifyUserPassDependsOnThePepper(t *testing.T) {
	useFastKdf(t, 8, 1)
	encoded, err := HashUserPass("Correct-Horse-9")
	require.NoError(t, err)

	// A copied database checked against any other pepper verifies nothing.
	useFreshServerSecrets(t)
	ok, _, err := VerifyUserPass(encoded, "Correct-Horse-9")
	require.NoError(t, err)
	require.False(t, ok)
}

func TestVerifyUserPassFlagsHashesMadeWithOlderParameters(t *testing.T) {
	useFastKdf(t, 8, 1)
	encoded, err := HashUserPass("Correct-Horse-9")
	require.NoError(t, err)

	useFastKdf(t, 16, 2)
	ok, needsRehash, err := VerifyUserPass(encoded, "Correct-Horse-9")
	require.NoError(t, err)
	require.True(t, ok, "older parameters still verify")
	require.True(t, needsRehash)

	ok, needsRehash, err = VerifyUserPass(encoded, "wrong")
	require.NoError(t, err)
	require.False(t, ok)
	require.False(t, needsRehash, "a failed check never asks for a rehash")
}

func TestVerifyUserPassRejectsMalformedAndUnboundedHashes(t *testing.T) {
	useFastKdf(t, 8, 1)
	for name, encoded := range map[string]string{
		"empty":             "",
		"bcrypt":            "$2a$10$abcdefghijklmnopqrstuuW2iTC8ueQ0lk8ArUUE5Z0kwQ7eZLL3i",
		"argon2i":           "$argon2i$v=19$m=8192,t=1,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"old version":       "$argon2id$v=16$m=8192,t=1,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"parallel lanes":    "$argon2id$v=19$m=8192,t=1,p=4$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"missing time":      "$argon2id$v=19$m=8192,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"huge memory":       "$argon2id$v=19$m=67108864,t=1,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"too many passes":   "$argon2id$v=19$m=8192,t=500,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"bad salt encoding": "$argon2id$v=19$m=8192,t=1,p=1$!!!$aGFzaGhhc2hoYXNoaGFzaA",
		"short hash":        "$argon2id$v=19$m=8192,t=1,p=1$c2FsdHNhbHRzYWx0$aGFzaA",
	} {
		t.Run(name, func(t *testing.T) {
			ok, needsRehash, err := VerifyUserPass(encoded, "anything")
			require.True(t, errors.Is(err, ErrUserPassHashMalformed), "got %v", err)
			require.False(t, ok)
			require.False(t, needsRehash)
		})
	}
}

func TestUserPassNeedsServerSecrets(t *testing.T) {
	useFastKdf(t, 8, 1)
	encoded, err := HashUserPass("Correct-Horse-9")
	require.NoError(t, err)
	withoutServerSecrets(t)
	_, err = HashUserPass("Correct-Horse-9")
	require.ErrorIs(t, err, ErrServerSecretsNotLoaded)
	_, _, err = VerifyUserPass(encoded, "Correct-Horse-9")
	require.ErrorIs(t, err, ErrServerSecretsNotLoaded)
}

func TestPasswordKdfConfigFallsBackToDefaultsOutsideBounds(t *testing.T) {
	useFastKdf(t, 4, 50)
	require.Equal(t, uint32(config.DefaultKdfMemoryMiB*1024), config.GetPasswordKdfMemoryKiB())
	require.Equal(t, uint32(config.DefaultKdfTime), config.GetPasswordKdfTime())
}
