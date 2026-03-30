package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/hkdf"
)

// GenerateX25519Keys generates a new X25519 key pair.
// The private key is created using cryptographically secure random bytes,
// and the public key is derived from it.
func GenerateX25519Keys() (priv, pub [32]byte, err error) {
	// Fill the private key with secure random data.
	if _, err := io.ReadFull(rand.Reader, priv[:]); err != nil {
		return priv, pub, err
	}

	// Derive the public key from the private key.
	curve25519.ScalarBaseMult(&pub, &priv)
	return priv, pub, nil
}

// DeriveMasterKey derives a 32-byte master key from the user's password
// using Argon2id and the provided salt.
func DeriveMasterKey(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 4, 32)
}

// EncryptPrivateKey encrypts the private key using the derived master key.
// XChaCha20-Poly1305 is used to provide confidentiality and integrity.
func EncryptPrivateKey(privKey [32]byte, masterKey []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(masterKey)
	if err != nil {
		return nil, err
	}

	// Generate a random nonce required by the AEAD cipher.
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	// Prepend the nonce to the ciphertext so it can be used during decryption.
	return aead.Seal(nonce, nonce, privKey[:], nil), nil
}

// EncryptFileContent encrypts the content of a file using the provided DEK
// (Data Encryption Key).
func EncryptFileContent(fileContent []byte, dek []byte) ([]byte, []byte, error) {
	aead, err := chacha20poly1305.NewX(dek)
	if err != nil {
		return nil, nil, err
	}

	// Generate a fresh nonce for this file encryption operation.
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}

	ciphertext := aead.Seal(nil, nonce, fileContent, nil)

	return ciphertext, nonce, nil
}

// GenerateDEK creates a random 32-byte Data Encryption Key.
func GenerateDEK() ([]byte, error) {
	dek := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, err
	}
	return dek, nil
}

// EncryptDEKWithPublicKey encrypts the DEK using the user's public key.
// It uses an ephemeral X25519 key pair to derive a shared secret, then
// derives a wrapping key with HKDF, and finally encrypts the DEK with XChaCha20-Poly1305.
func EncryptDEKWithPublicKey(dek []byte, userPubKey [32]byte) ([]byte, []byte, error) {
	var ephPriv, ephPub [32]byte

	// Generate an ephemeral private key.
	if _, err := io.ReadFull(rand.Reader, ephPriv[:]); err != nil {
		return nil, nil, err
	}

	// Derive the corresponding ephemeral public key.
	curve25519.ScalarBaseMult(&ephPub, &ephPriv)

	// Compute the shared secret using the ephemeral private key and the user's public key.
	sharedSecret, err := curve25519.X25519(ephPriv[:], userPubKey[:])
	if err != nil {
		return nil, nil, err
	}

	// Derive a symmetric wrapping key from the shared secret.
	kdf := hkdf.New(sha256.New, sharedSecret, nil, nil)
	wrapKey := make([]byte, 32)
	if _, err := io.ReadFull(kdf, wrapKey); err != nil {
		return nil, nil, err
	}

	aead, err := chacha20poly1305.NewX(wrapKey)
	if err != nil {
		return nil, nil, err
	}

	// Generate a nonce for DEK encryption.
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}

	// Encrypt the DEK and prepend the nonce.
	encryptedDEK := aead.Seal(nonce, nonce, dek, nil)

	// The final payload contains the ephemeral public key followed by the encrypted DEK.
	finalPayload := append(ephPub[:], encryptedDEK...)

	return finalPayload, nonce, nil
}

// DecryptPrivateKey decrypts the encrypted private key using the master key.
func DecryptPrivateKey(encPrivKey []byte, masterKey []byte) ([32]byte, error) {
	var privKey [32]byte

	aead, err := chacha20poly1305.NewX(masterKey)
	if err != nil {
		return privKey, err
	}

	nonceSize := aead.NonceSize()
	if len(encPrivKey) < nonceSize {
		return privKey, errors.New("encrypted private key is corrupted")
	}

	nonce, ciphertext := encPrivKey[:nonceSize], encPrivKey[nonceSize:]

	decryptedBytes, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return privKey, errors.New("failed to decrypt private key (wrong password?)")
	}

	copy(privKey[:], decryptedBytes)
	return privKey, nil
}

// DecryptDEKWithPrivateKey decrypts the DEK using the user's private key.
// The payload is expected to contain the ephemeral public key followed by
// the encrypted DEK.
func DecryptDEKWithPrivateKey(payload []byte, nonce []byte, userPrivKey [32]byte) ([]byte, error) {
	// The payload must at least contain:
	// 32 bytes of ephemeral public key + nonce + authentication tag.
	if len(payload) < 72 {
		return nil, errors.New("DEK payload is too short")
	}

	var ephPub [32]byte
	copy(ephPub[:], payload[:32])
	encryptedDEK := payload[32:]

	// Recompute the shared secret using the user's private key and the ephemeral public key.
	sharedSecret, err := curve25519.X25519(userPrivKey[:], ephPub[:])
	if err != nil {
		return nil, err
	}

	// Derive the same wrapping key used during encryption.
	kdf := hkdf.New(sha256.New, sharedSecret, nil, nil)
	wrapKey := make([]byte, 32)
	if _, err := io.ReadFull(kdf, wrapKey); err != nil {
		return nil, err
	}

	aead, err := chacha20poly1305.NewX(wrapKey)
	if err != nil {
		return nil, err
	}

	nonceSize := aead.NonceSize()

	// Validate that the encrypted DEK contains at least the nonce.
	if len(encryptedDEK) < nonceSize {
		return nil, errors.New("encrypted DEK is corrupted")
	}

	nonce, ciphertext := encryptedDEK[:nonceSize], encryptedDEK[nonceSize:]

	return aead.Open(nil, nonce, ciphertext, nil)
}

// DecryptFileContent decrypts file content using the provided DEK.
func DecryptFileContent(encryptedContent []byte, nonce []byte, dek []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(dek)
	if err != nil {
		return nil, err
	}

	nonceSize := aead.NonceSize()
	if len(encryptedContent) < nonceSize {
		return nil, errors.New("file content is corrupted")
	}

	nonce, ciphertext := encryptedContent[:nonceSize], encryptedContent[nonceSize:]

	return aead.Open(nil, nonce, ciphertext, nil)
}
