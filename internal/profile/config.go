package profile

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Account struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ControlURL string `json:"controlURL"`
	Enabled    bool   `json:"enabled"`
}

type Config struct {
	Theme    string    `json:"theme"`
	Accounts []Account `json:"accounts"`
}

func New(name, server string) (Account, error) {
	var id [16]byte
	rand.Read(id[:])
	a := Account{ID: hex.EncodeToString(id[:]), Name: strings.TrimSpace(name), ControlURL: strings.TrimSpace(server), Enabled: true}
	if err := a.Validate(); err != nil {
		return Account{}, err
	}
	a.ControlURL = strings.TrimRight(a.ControlURL, "/")
	return a, nil
}

var validID = regexp.MustCompile(`^[a-f0-9]{32}$`)

func ValidID(id string) bool { return validID.MatchString(id) }

func (a Account) Validate() error {
	if !ValidID(a.ID) {
		return errors.New("Invalid account ID")
	}
	if strings.ContainsAny(a.Name, "\x00\r\n") || strings.TrimSpace(a.Name) == "" {
		return errors.New("Enter an account name")
	}
	if len(a.Name) > 80 {
		return errors.New("Account name is too long")
	}
	if a.ControlURL != "" {
		u, err := url.Parse(a.ControlURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("Use an HTTPS server URL without credentials, query or fragment")
		}
	}
	return nil
}

func (a Account) Dir(root string) string { return filepath.Join(root, "accounts", a.ID) }

func Load(root string) (Config, error) {
	c := Config{Theme: "system"}
	b, err := os.ReadFile(filepath.Join(root, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	if c.Theme != "dark" && c.Theme != "light" {
		c.Theme = "system"
	}
	seen := map[string]bool{}
	for _, a := range c.Accounts {
		if err := a.Validate(); err != nil {
			return c, err
		}
		if seen[a.ID] {
			return c, fmt.Errorf("duplicate account ID %s", a.ID)
		}
		seen[a.ID] = true
	}
	return c, nil
}

func (c Config) Save(root string) error {
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(root, "config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(c)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(root, "config.json"))
}
