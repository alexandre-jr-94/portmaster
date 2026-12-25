package applock

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/crypto/argon2"

	"github.com/safing/portmaster/base/utils"
)

const (
	algorithmArgon2id = "argon2id"

	saltSize = 16
	hashSize = 32

	// Default hashing parameters. These follow the OWASP recommendations.
	defaultTime    = 2
	defaultMemory  = 19 * 1024 // KiB
	defaultThreads = 1

	// Upper limits for loaded hashing parameters, so that a damaged file cannot
	// exhaust the system.
	maxTime   = 100
	maxMemory = 1024 * 1024 // KiB
)

var errInvalidHash = errors.New("invalid password hash")

// passwordHash is a salted password hash including all parameters that are
// needed to verify a password. This is also what is saved to disk. The password
// itself is never saved.
type passwordHash struct {
	Algorithm string `json:"algorithm"`
	Time      uint32 `json:"time"`
	Memory    uint32 `json:"memory"`
	Threads   uint8  `json:"threads"`
	Salt      []byte `json:"salt"`
	Hash      []byte `json:"hash"`
}

func hashPassword(password string) (*passwordHash, error) {
	salt := make([]byte, saltSize)
	_, err := rand.Read(salt)
	if err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}

	ph := &passwordHash{
		Algorithm: algorithmArgon2id,
		Time:      defaultTime,
		Memory:    defaultMemory,
		Threads:   defaultThreads,
		Salt:      salt,
	}
	ph.Hash = ph.derive(password, hashSize)
	return ph, nil
}

func (ph *passwordHash) derive(password string, size int) []byte {
	return argon2.IDKey([]byte(password), ph.Salt, ph.Time, ph.Memory, ph.Threads, uint32(size)) //nolint:gosec // Size is limited by check().
}

// matches returns whether the given password is the hashed password.
func (ph *passwordHash) matches(password string) bool {
	return subtle.ConstantTimeCompare(ph.derive(password, len(ph.Hash)), ph.Hash) == 1
}

// check returns an error if the hash cannot be used to verify passwords.
func (ph *passwordHash) check() error {
	switch {
	case ph.Algorithm != algorithmArgon2id:
		return fmt.Errorf("%w: unsupported algorithm %q", errInvalidHash, ph.Algorithm)
	case ph.Time < 1 || ph.Time > maxTime:
		return fmt.Errorf("%w: invalid time parameter", errInvalidHash)
	case ph.Memory < 1 || ph.Memory > maxMemory:
		return fmt.Errorf("%w: invalid memory parameter", errInvalidHash)
	case ph.Threads < 1:
		return fmt.Errorf("%w: invalid threads parameter", errInvalidHash)
	case len(ph.Salt) < saltSize:
		return fmt.Errorf("%w: invalid salt", errInvalidHash)
	case len(ph.Hash) != hashSize:
		return fmt.Errorf("%w: invalid size", errInvalidHash)
	}
	return nil
}

// loadPasswordHash loads the password hash from the given file.
// It returns nil, if the file does not exist, ie. no password is set.
func loadPasswordHash(path string) (*passwordHash, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil //nolint:nilnil // No password is not an error.
		}
		return nil, err
	}

	ph := &passwordHash{}
	err = json.Unmarshal(data, ph)
	if err != nil {
		return nil, err
	}
	err = ph.check()
	if err != nil {
		return nil, err
	}
	return ph, nil
}

// save atomically writes the password hash to the given file.
func (ph *passwordHash) save(path string) error {
	data, err := json.MarshalIndent(ph, "", "  ")
	if err != nil {
		return err
	}

	err = utils.CreateAtomic(path, bytes.NewReader(data), &utils.AtomicFileOptions{
		Mode:    utils.AdminOnlyPermission.AsUnixPermission(),
		TempDir: filepath.Dir(path),
	})
	if err != nil {
		return err
	}

	// Also set permissions on Windows, where file modes have no effect.
	return utils.SetFilePermission(path, utils.AdminOnlyPermission)
}
