package crypto

import (
	"crypto/rand"
	"io"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/curve25519"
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
