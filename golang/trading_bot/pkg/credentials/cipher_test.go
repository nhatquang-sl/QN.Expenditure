package credentials_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"trading_bot/pkg/credentials"
)

var key = bytes.Repeat([]byte{7}, 32)

func TestCipher_RoundTrip(t *testing.T) {
	c, err := credentials.NewCipher(key, 1)
	require.NoError(t, err)

	sealed, err := c.Encrypt("my-api-secret")
	require.NoError(t, err)
	opened, err := c.Decrypt(sealed, 1)

	require.NoError(t, err)
	assert.Equal(t, "my-api-secret", opened)
	assert.NotContains(t, string(sealed), "my-api-secret", "stored bytes do not hold the plaintext")
}

func TestCipher_EncryptingTwiceGivesDifferentBytes(t *testing.T) {
	c, _ := credentials.NewCipher(key, 1)
	a, _ := c.Encrypt("same")
	b, _ := c.Encrypt("same")
	assert.NotEqual(t, a, b, "a fresh nonce every time")
}

func TestCipher_WrongKey_FailsToDecrypt(t *testing.T) {
	c, _ := credentials.NewCipher(key, 1)
	other, _ := credentials.NewCipher(bytes.Repeat([]byte{8}, 32), 1)
	sealed, _ := c.Encrypt("secret")

	_, err := other.Decrypt(sealed, 1)

	assert.Error(t, err)
}

func TestCipher_TamperedBytes_FailToDecrypt(t *testing.T) {
	c, _ := credentials.NewCipher(key, 1)
	sealed, _ := c.Encrypt("secret")
	sealed[len(sealed)-1] ^= 0xff

	_, err := c.Decrypt(sealed, 1)

	assert.Error(t, err)
}

func TestCipher_OtherKeyVersion_IsRejected(t *testing.T) {
	c, _ := credentials.NewCipher(key, 2)
	sealed, _ := c.Encrypt("secret")

	_, err := c.Decrypt(sealed, 1)

	assert.ErrorIs(t, err, credentials.ErrKeyVersion)
}

func TestNewCipher_KeyMustBe32Bytes(t *testing.T) {
	_, err := credentials.NewCipher([]byte("short"), 1)
	assert.Error(t, err)
}

func TestCipher_SealKeys_OpenKeysReturnsAllThree(t *testing.T) {
	c, _ := credentials.NewCipher(key, 3)
	keys := credentials.Keys{APIKey: "key", APISecret: "secret", Passphrase: "pass"}

	sealed, err := c.SealKeys(keys)
	require.NoError(t, err)
	opened, err := c.OpenKeys(sealed)

	require.NoError(t, err)
	assert.Equal(t, keys, opened)
	assert.Equal(t, 3, sealed.KeyVersion, "sealed under the cipher's version")
}

func TestCipher_OpenKeys_OtherKeyVersion_Fails(t *testing.T) {
	old, _ := credentials.NewCipher(key, 1)
	current, _ := credentials.NewCipher(key, 2)
	sealed, _ := old.SealKeys(credentials.Keys{APIKey: "key", APISecret: "secret", Passphrase: "pass"})

	_, err := current.OpenKeys(sealed)

	assert.ErrorIs(t, err, credentials.ErrKeyVersion)
}
