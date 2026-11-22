package garmin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// KeyEnvVar holds the Personal API key directly. It takes precedence over
	// the key file.
	KeyEnvVar = "GARMIN_PERSONAL_API_KEY"
	// KeyFileEnvVar overrides the key file location.
	KeyFileEnvVar = "GARMIN_PERSONAL_API_KEY_FILE"
	// KeyPageURL is where you create and delete Personal API keys.
	KeyPageURL = "https://connect.garmin.com/app/settings/personalApiToken"
)

// ErrNoKey means no Personal API key is configured.
var ErrNoKey = errors.New("no Garmin Personal API key: create one at " + KeyPageURL +
	" and run `garmin-go-mcp login` in a terminal")

// DefaultKeyPath returns $GARMIN_PERSONAL_API_KEY_FILE if set, else
// ~/.config/garmin/connect-personal-api-key, the same file Garmin's own
// gc-personal CLI reads.
func DefaultKeyPath() (string, error) {
	if p := os.Getenv(KeyFileEnvVar); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "garmin", "connect-personal-api-key"), nil
}

// ResolveKey returns the key from $GARMIN_PERSONAL_API_KEY, or else from the
// key file. A missing or empty file is ErrNoKey.
func ResolveKey(path string) (string, error) {
	if k := strings.TrimSpace(os.Getenv(KeyEnvVar)); k != "" {
		return k, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNoKey
	}
	if err != nil {
		return "", fmt.Errorf("reading API key file: %w", err)
	}
	k := strings.TrimSpace(string(b))
	if k == "" {
		return "", ErrNoKey
	}
	return k, nil
}

// SaveKey writes the key with owner-only permissions, replacing the file
// atomically.
func SaveKey(path, key string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".garmin-key-*.tmp") // created 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(strings.TrimSpace(key) + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
