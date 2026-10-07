// Command hexlm-codesign makes the code signing key of a software line and signs the manifests of
// its builds. The private key stays on the owner's machine; the console only ever takes the public
// key, the manifest and its signature.
//
// Usage:
//
//	hexlm-codesign keygen [-out codesign.key]
//	hexlm-codesign pubkey [-key codesign.key]
//	hexlm-codesign sign -software ID -version ID -number 1.2.0 -code 120 -platform windows
//	    -url https://example.com/setup.exe -package setup.exe [-min 0] [-key codesign.key] [-out manifest]
//	hexlm-codesign verify -pub BASE64 -manifest manifest.json -sig manifest.sig [-package setup.exe]
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "hexlm-codesign:", err)
		os.Exit(1)
	}
}

const usage = `usage:
  hexlm-codesign keygen [-out codesign.key]
  hexlm-codesign pubkey [-key codesign.key]
  hexlm-codesign sign -software ID -version ID -number 1.2.0 -code 120 -platform windows -url URL -package FILE [-min 0] [-key codesign.key] [-out manifest]
  hexlm-codesign verify -pub BASE64 -manifest manifest.json -sig manifest.sig [-package FILE]`

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "keygen":
		return keygen(args[1:], out)
	case "pubkey":
		return pubkey(args[1:], out)
	case "sign":
		return sign(args[1:], out)
	case "verify":
		return verify(args[1:], out)
	}
	return errors.New(usage)
}

func newFlags(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	return flags
}

// keygen writes a new private key and prints the public key to register in the console. It never
// overwrites a key file: losing the old key would stop every build signed with it from upgrading.
func keygen(args []string, out io.Writer) error {
	flags := newFlags("keygen")
	path := flags.String("out", "codesign.key", "where to write the private key")
	if err := flags.Parse(args); err != nil {
		return err
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(*path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("write the private key: %w", err)
	}
	_, err = fmt.Fprintln(file, base64.StdEncoding.EncodeToString(private.Seed()))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write the private key: %w", err)
	}
	if _, err := fmt.Fprintf(out, "private key: %s (keep it offline; anyone holding it can sign builds your terminals install)\n", *path); err != nil {
		return err
	}
	return printPublic(out, public)
}

func pubkey(args []string, out io.Writer) error {
	flags := newFlags("pubkey")
	path := flags.String("key", "codesign.key", "the private key file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	private, err := readPrivateKey(*path)
	if err != nil {
		return err
	}
	return printPublic(out, private.Public().(ed25519.PublicKey))
}

func printPublic(out io.Writer, public ed25519.PublicKey) error {
	_, err := fmt.Fprintf(out, "public key:  %s\nfingerprint: %s\n", codesign.EncodePublicKey(public), codesign.Fingerprint(public))
	return err
}

func readPrivateKey(path string) (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- the owner names their own key file
	if err != nil {
		return nil, fmt.Errorf("read the private key: %w", err)
	}
	seed, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("the private key file is not one this tool wrote")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// packageDigest returns the size and lowercase hex SHA-256 of a package file.
func packageDigest(path string) (int64, string, error) {
	file, err := os.Open(path) // #nosec G304 -- the owner names their own package
	if err != nil {
		return 0, "", fmt.Errorf("read the package: %w", err)
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return 0, "", fmt.Errorf("read the package: %w", err)
	}
	return size, hex.EncodeToString(hash.Sum(nil)), nil
}

// sign writes the manifest of a build and its signature, ready to hand in on the version's row of
// the console. The fields must be the version's own: the console refuses a manifest that does not
// match the version it is handed in for.
func sign(args []string, out io.Writer) error {
	flags := newFlags("sign")
	keyPath := flags.String("key", "codesign.key", "the private key file")
	software := flags.String("software", "", "the software line ID")
	version := flags.String("version", "", "the version ID")
	number := flags.String("number", "", "the version number")
	code := flags.Int64("code", 0, "the version code")
	platform := flags.String("platform", "", "the platform of the version")
	link := flags.String("url", "", "the download link of the package")
	pkg := flags.String("package", "", "the package file")
	minCode := flags.Int64("min", 0, "the lowest version code the package installs over; 0 means any")
	base := flags.String("out", "manifest", "where to write the manifest (.json) and its signature (.sig)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *pkg == "" {
		return errors.New("-package is required")
	}
	private, err := readPrivateKey(*keyPath)
	if err != nil {
		return err
	}
	size, digest, err := packageDigest(*pkg)
	if err != nil {
		return err
	}
	manifest := &codesign.Manifest{
		Format: codesign.Format, SoftwareID: *software, VersionID: *version, VersionNumber: *number,
		VersionCode: *code, Platform: *platform, DownloadURL: *link, SizeBytes: size, SHA256: digest,
		MinVersionCode: *minCode,
	}
	raw, err := codesign.Encode(manifest)
	var fieldErr *codesign.FieldError
	if errors.As(err, &fieldErr) {
		return fmt.Errorf("-%s is missing or invalid", flagOf(fieldErr.Field))
	}
	if err != nil {
		return err
	}
	signature := codesign.Sign(private, raw)
	if err := os.WriteFile(*base+".json", raw, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(*base+".sig", []byte(base64.StdEncoding.EncodeToString(signature)+"\n"), 0o600); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "signed %s\nmanifest:  %s.json\nsignature: %s.sig\n", manifest.Describe(), *base, *base)
	return err
}

// flagOf names the flag that sets a manifest field.
func flagOf(field string) string {
	switch field {
	case "software_id":
		return "software"
	case "version_id":
		return "version"
	case "version_number":
		return "number"
	case "version_code":
		return "code"
	case "download_url":
		return "url"
	case "min_version_code":
		return "min"
	case "size_bytes", "sha256":
		return "package"
	}
	return field
}

// verify checks a manifest the way a terminal does before installing: the signature first, then the
// package against the manifest when one is given.
func verify(args []string, out io.Writer) error {
	flags := newFlags("verify")
	pub := flags.String("pub", "", "the public key registered in the console")
	manifestPath := flags.String("manifest", "manifest.json", "the manifest")
	sigPath := flags.String("sig", "manifest.sig", "its signature")
	pkg := flags.String("package", "", "the package to check against the manifest")
	if err := flags.Parse(args); err != nil {
		return err
	}
	public, err := codesign.ParsePublicKey(*pub)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(*manifestPath)
	if err != nil {
		return fmt.Errorf("read the manifest: %w", err)
	}
	encoded, err := os.ReadFile(*sigPath)
	if err != nil {
		return fmt.Errorf("read the signature: %w", err)
	}
	signature, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil || !codesign.Verify(public, raw, signature) {
		return errors.New("the signature does not verify with this public key")
	}
	manifest, err := codesign.Parse(raw)
	if err != nil {
		return err
	}
	if *pkg != "" {
		size, digest, err := packageDigest(*pkg)
		if err != nil {
			return err
		}
		if size != manifest.SizeBytes || digest != manifest.SHA256 {
			return errors.New("the package is not the one the manifest describes")
		}
	}
	_, err = fmt.Fprintf(out, "verified %s\n", manifest.Describe())
	return err
}
