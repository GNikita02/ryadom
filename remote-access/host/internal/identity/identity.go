package identity

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

const (
	idLen  = 16
	keyLen = 32
	fileSz = idLen + keyLen
)

type Identity struct {
	HostID [idLen]byte
	Key    [keyLen]byte
}

func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "ryadom")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func Load() (Identity, error) {
	dir, err := Dir()
	if err != nil {
		return Identity{}, err
	}
	path := filepath.Join(dir, "identity")
	b, err := os.ReadFile(path)
	if err == nil && len(b) == fileSz {
		var id Identity
		copy(id.HostID[:], b[:idLen])
		copy(id.Key[:], b[idLen:])
		return id, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) && len(b) != 0 {
		return Identity{}, err
	}
	var id Identity
	if _, err := rand.Read(id.HostID[:]); err != nil {
		return Identity{}, err
	}
	if _, err := rand.Read(id.Key[:]); err != nil {
		return Identity{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return Identity{}, err
	}
	raw := append(append([]byte{}, id.HostID[:]...), id.Key[:]...)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return Identity{}, err
	}
	return id, nil
}
