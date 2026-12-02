// Password checks the status page login, set with `data-proxy reset-admin`.
package services

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"os"
	"regexp"

	"data-proxy/internal/repositories"
)

// DefaultAdminUser is the login until reset-admin is run with -user.
const DefaultAdminUser = "admin"

var adminUserRE = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,64}$`)

type Password struct{ store *repositories.AdminStore }

func NewPassword(store *repositories.AdminStore) *Password { return &Password{store: store} }

// Check refuses everyone until reset-admin has run, or if admin.json is damaged.
func (s *Password) Check(user, pass string) (bool, error) {
	login, ok, err := s.store.Get()
	if err != nil || !ok {
		return false, err
	}
	sum := sha256.Sum256([]byte(pass))
	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(login.User)) == 1
	passOK := subtle.ConstantTimeCompare(sum[:], login.Hash[:]) == 1
	return userOK && passOK, nil
}

func (s *Password) Configured() bool {
	_, ok, err := s.store.Get()
	return ok || err != nil
}

// ResetAdmin makes a new password and saves only its hash. An empty user keeps
// the current login (or DefaultAdminUser the first time). A running proxy uses
// the new login from the next request.
func ResetAdmin(stateDir, user string) (login, pass string, err error) {
	// The proxy creates the folder on its first start, with the right owner.
	if _, err := os.Stat(stateDir); err != nil {
		return "", "", fmt.Errorf("admin.state_dir: %w (start the proxy once first)", err)
	}
	if user == "" {
		user = DefaultAdminUser
		if cur, ok, _ := repositories.NewAdminStore(stateDir).Get(); ok {
			user = cur.User
		}
	} else if !adminUserRE.MatchString(user) {
		return "", "", errors.New("user: use 1-64 letters, digits, '.', '_' or '-'")
	}
	pass, hash, err := NewKey()
	if err != nil {
		return "", "", err
	}
	if err := repositories.WriteAdmin(stateDir, user, hash); err != nil {
		return "", "", err
	}
	return user, pass, nil
}
