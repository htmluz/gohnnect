package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncryptDecrypt_RoundTrip(t *testing.T) {
	password := "super-secret-password"
	plaintext := "this is a secret credential value"

	ciphertext, err := Encrypt(plaintext, password)
	require.NoError(t, err)
	assert.NotEmpty(t, ciphertext)
	assert.NotEqual(t, plaintext, ciphertext)

	decrypted, err := Decrypt(ciphertext, password)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

func TestEncrypt_ProducesDifferentCiphertexts(t *testing.T) {
	password := "password"
	plaintext := "same plaintext"

	c1, err := Encrypt(plaintext, password)
	require.NoError(t, err)

	c2, err := Encrypt(plaintext, password)
	require.NoError(t, err)

	// Each encryption should produce a different ciphertext (random nonce).
	assert.NotEqual(t, c1, c2)
}

func TestDecrypt_WrongPassword(t *testing.T) {
	ciphertext, err := Encrypt("secret", "correct-password")
	require.NoError(t, err)

	_, err = Decrypt(ciphertext, "wrong-password")
	assert.Error(t, err)
}

func TestDecrypt_EmptyCiphertext(t *testing.T) {
	_, err := Decrypt("", "password")
	assert.Error(t, err)
}

func TestEncryptDecrypt_EmptyPlaintext(t *testing.T) {
	password := "password"
	ciphertext, err := Encrypt("", password)
	require.NoError(t, err)

	decrypted, err := Decrypt(ciphertext, password)
	require.NoError(t, err)
	assert.Equal(t, "", decrypted)
}
