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

// Generates a key pair
func GenerateX25519Keys() (priv, pub [32]byte, err error) {
	//
	if _, err := io.ReadFull(rand.Reader, priv[:]); err != nil {
		return priv, pub, err
	}

	// Derive the public key
	curve25519.ScalarBaseMult(&pub, &priv)
	return priv, pub, nil
}

// Uses Argon2id to create a master key
func DeriveMasterKey(password string, salt []byte) []byte {

	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 4, 32)
}

func EncryptPrivateKey(privKey [32]byte, masterKey []byte) ([]byte, error) {

	aead, err := chacha20poly1305.NewX(masterKey)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	return aead.Seal(nonce, nonce, privKey[:], nil), nil
}

func EncryptFileContent(fileContent []byte, dek []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(dek)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	return aead.Seal(nonce, nonce, fileContent, nil), nil
}

func GenerateDEK() ([]byte, error) {
	dek := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, err
	}
	return dek, nil
}

func EncryptDEKWithPublicKey(dek []byte, userPubKey [32]byte) ([]byte, error) {

	var ephPriv, ephPub [32]byte
	if _, err := io.ReadFull(rand.Reader, ephPriv[:]); err != nil {
		return nil, err
	}
	curve25519.ScalarBaseMult(&ephPub, &ephPriv)

	sharedSecret, err := curve25519.X25519(ephPriv[:], userPubKey[:])
	if err != nil {
		return nil, err
	}

	kdf := hkdf.New(sha256.New, sharedSecret, nil, nil)
	wrapKey := make([]byte, 32)
	if _, err := io.ReadFull(kdf, wrapKey); err != nil {
		return nil, err
	}

	aead, err := chacha20poly1305.NewX(wrapKey)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	encryptedDEK := aead.Seal(nonce, nonce, dek, nil)

	finalPayload := append(ephPub[:], encryptedDEK...)

	return finalPayload, nil
}

func DecryptPrivateKey(encPrivKey []byte, masterKey []byte) ([32]byte, error) {
	var privKey [32]byte
	aead, err := chacha20poly1305.NewX(masterKey)
	if err != nil {
		return privKey, err
	}

	nonceSize := aead.NonceSize()
	if len(encPrivKey) < nonceSize {
		return privKey, errors.New("chave privada cifrada está corrompida")
	}

	nonce, ciphertext := encPrivKey[:nonceSize], encPrivKey[nonceSize:]

	decryptedBytes, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return privKey, errors.New("falha ao decifrar chave privada (password errada?)")
	}

	copy(privKey[:], decryptedBytes)
	return privKey, nil
}

func DecryptDEKWithPrivateKey(payload []byte, userPrivKey [32]byte) ([]byte, error) {

	if len(payload) < 72 {
		return nil, errors.New("payload da DEK é demasiado curto")
	}

	var ephPub [32]byte
	copy(ephPub[:], payload[:32])
	encryptedDEK := payload[32:]

	sharedSecret, err := curve25519.X25519(userPrivKey[:], ephPub[:])
	if err != nil {
		return nil, err
	}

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
	nonce, ciphertext := encryptedDEK[:nonceSize], encryptedDEK[nonceSize:]

	return aead.Open(nil, nonce, ciphertext, nil)
}

func DecryptFileContent(encryptedContent []byte, dek []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(dek)
	if err != nil {
		return nil, err
	}

	nonceSize := aead.NonceSize()
	if len(encryptedContent) < nonceSize {
		return nil, errors.New("conteúdo do ficheiro está corrompido")
	}

	nonce, ciphertext := encryptedContent[:nonceSize], encryptedContent[nonceSize:]

	return aead.Open(nil, nonce, ciphertext, nil)
}
