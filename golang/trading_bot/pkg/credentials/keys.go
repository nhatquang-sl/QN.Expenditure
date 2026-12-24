package credentials

import "fmt"

// Keys are a user's exchange API credentials in plain text. They exist only in
// memory: on their way into storage (SealKeys) or out of it to call KuCoin
// (OpenKeys).
type Keys struct {
	APIKey     string
	APISecret  string
	Passphrase string
}

// SealedKeys are Keys as stored: each field sealed separately, plus the key
// version needed to open them.
type SealedKeys struct {
	APIKey     []byte
	APISecret  []byte
	Passphrase []byte
	KeyVersion int
}

// SealKeys seals all three fields under this Cipher's key version.
func (c *Cipher) SealKeys(k Keys) (SealedKeys, error) {
	s := SealedKeys{KeyVersion: c.version}
	for _, f := range []struct {
		dst   *[]byte
		plain string
	}{{&s.APIKey, k.APIKey}, {&s.APISecret, k.APISecret}, {&s.Passphrase, k.Passphrase}} {
		sealed, err := c.Encrypt(f.plain)
		if err != nil {
			return SealedKeys{}, err
		}
		*f.dst = sealed
	}
	return s, nil
}

// OpenKeys opens all three fields; it fails with ErrKeyVersion when they were
// sealed under another key version.
func (c *Cipher) OpenKeys(s SealedKeys) (Keys, error) {
	var k Keys
	for _, f := range []struct {
		dst    *string
		sealed []byte
	}{{&k.APIKey, s.APIKey}, {&k.APISecret, s.APISecret}, {&k.Passphrase, s.Passphrase}} {
		plain, err := c.Decrypt(f.sealed, s.KeyVersion)
		if err != nil {
			return Keys{}, fmt.Errorf("opening keys: %w", err)
		}
		*f.dst = plain
	}
	return k, nil
}
