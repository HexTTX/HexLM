package services

import (
	"hexlm/database/models"
	"hexlm/internal/kit"
)

// GenerateAppKeys gives a new line its key set: the secret, obfuscation and signing keys and the
// ML-KEM-768, Ed25519 and X25519 key pairs. The App hooks encrypt the private halves on save.
func GenerateAppKeys(app *models.App) error {
	mlkemPublic, mlkemPrivate, err := kit.GenerateMLKEM768Keys()
	if err != nil {
		return err
	}
	edPublic, edPrivate, err := kit.GenerateEd25519Keys()
	if err != nil {
		return err
	}
	x25519Public, x25519Private, err := kit.GenerateX25519Keys()
	if err != nil {
		return err
	}
	secretKey, err := kit.GenerateSecretKey()
	if err != nil {
		return err
	}
	obfuscationKey, err := kit.GenerateSecretKey()
	if err != nil {
		return err
	}
	signKey, err := kit.GenerateSecretKey()
	if err != nil {
		return err
	}
	app.SecretKey = secretKey
	app.ObfuscationKey = obfuscationKey
	app.SignKey = signKey
	app.MLKEMPublicKey, app.MLKEMPrivateKey = mlkemPublic, mlkemPrivate
	app.EdPublicKey, app.EdPrivateKey = edPublic, edPrivate
	app.X25519PublicKey, app.X25519PrivateKey = x25519Public, x25519Private
	return nil
}
