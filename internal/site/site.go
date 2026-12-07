// Package site finds what the app keeps about a site on this machine: the
// data directory, the connection in settings.json, the token in the system
// keychain and the cache file. The app and the kite command line share it.
package site

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

// App is an installed Kite: its data directory name and keychain service.
type App struct {
	Name       string
	Identifier string
}

var (
	Release = App{Name: "Kite", Identifier: "dev.kite.jira"}
	Dev     = App{Name: "Kite Dev", Identifier: "dev.kite.jira.dev"}
)

// SecretKey is the keychain account that holds the token or password.
const SecretKey = "site-secret"

// Conn is how to reach a site, as the app's Settings saved it.
type Conn struct {
	BaseURL string `json:"baseUrl,omitempty"`
	Auth    string `json:"auth,omitempty"`
	User    string `json:"user,omitempty"`
	CAFile  string `json:"caFile,omitempty"`
	Sample  bool   `json:"sample,omitempty"`
	// CLIWrites lets the kite command change issues.
	CLIWrites bool `json:"cliWrites,omitempty"`
}

// File is the cache database of a site, inside the data directory.
func File(base string) string {
	sum := sha256.Sum256([]byte(strings.TrimRight(base, "/")))
	return fmt.Sprintf("cache-%x.db", sum[:6])
}

// SampleFile is the cache database of the sample site.
const SampleFile = "cache-sample.db"

// IssueKey is the shelf key of one issue.
func IssueKey(key string) string { return "issue:" + key }

// Dir is the data directory of app.
func (a App) Dir() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, a.Name), nil
}

// ReadConn reads the connection from settings.json in dir.
func ReadConn(dir string) (Conn, error) {
	var c Conn
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	if c.Auth == "" {
		c.Auth = "bearer"
	}
	return c, nil
}

// Secret reads the token or password the app stored, from the keychain or,
// where there is none, from the file the app falls back to.
func (a App) Secret(dir string) (string, error) {
	b, err := mygo.Secrets.Service(a.Identifier).Get(SecretKey)
	if err == nil {
		return strings.TrimSpace(string(b)), nil
	}
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return "", nil
	}
	if errors.Is(err, errors.ErrUnsupported) {
		raw, ferr := os.ReadFile(filepath.Join(dir, "secret"))
		if ferr == nil {
			return strings.TrimSpace(string(raw)), nil
		}
	}
	return "", err
}
