package main

import (
	"crypto/rand"
	"io"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/curve25519"
)

// Generates a key pair
func GenerateX25519Keys() (priv, pub [32]byte, err error) {
	//
	if _, err := io.ReadFull(rand.Reader, priv[:]); err != nil {
		return priv, pub, err
	}

	// Deriva a chave pública na curva X25519
	curve25519.ScalarBaseMult(&pub, &priv)
	return priv, pub, nil
}

// Uses Argon2id to create a master key
func DeriveMasterKey(password string, salt []byte) []byte {

	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 4, 32)
}

func EncryptPrivateKey(privKey [32]byte, masterKey []byte) ([]byte, error) {
	// Usamos o algoritmo de Criptografia Simétrica definido no Ponto 7 do PDF
	aead, err := chacha20poly1305.NewX(masterKey)
	if err != nil {
		return nil, err
	}

	// XChaCha20 exige um nonce (número aleatório) de 24 bytes
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	// Retorna o pacote encriptado (Nonce + Chave Cifrada + Tag de Integridade)
	return aead.Seal(nonce, nonce, privKey[:], nil), nil
}
