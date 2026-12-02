package services

import (
	"errors"
	"strings"
	"testing"
)

func TestCreateKey(t *testing.T) {
	keys, _ := newKeys(t)

	created, err := keys.Create("app", "  production  ", "10.0.0.1")

	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Key, KeyPrefix) || created.Label != "production" {
		t.Errorf("bad key: %+v", created)
	}
	if list, _ := keys.List("app"); len(list) != 1 || list[0].ID != created.ID {
		t.Errorf("list: %+v", list)
	}
}

func TestCreatedKeyWorksAtOnce(t *testing.T) {
	keys, auth := newKeys(t)

	created, _ := keys.Create("app", "", "")

	c, keyID, err := auth.Authenticate(created.Key, anyIP)
	if err != nil || c.Name() != "app" || keyID != created.ID {
		t.Errorf("new key not accepted: %v %v", keyID, err)
	}
}

func TestRevokedKeyStopsWorking(t *testing.T) {
	keys, auth := newKeys(t)
	created, _ := keys.Create("app", "", "")

	if err := keys.Revoke("app", created.ID); err != nil {
		t.Fatal(err)
	}

	if _, _, err := auth.Authenticate(created.Key, anyIP); err == nil {
		t.Error("revoked key still accepted")
	}
	if err := keys.Revoke("app", created.ID); !errors.Is(err, ErrKeyNotFound) {
		t.Errorf("revoke twice: want ErrKeyNotFound, got %v", err)
	}
}

func TestKeyErrors(t *testing.T) {
	keys, _ := newKeys(t)
	cases := []struct {
		name string
		err  error
		want error
	}{
		{"create for unknown client", createErr(keys, "nobody", ""), ErrNoClient},
		{"label over 64 characters", createErr(keys, "app", strings.Repeat("x", 65)), ErrKeyLabel},
		{"list for unknown client", listErr(keys, "nobody"), ErrNoClient},
		{"revoke unknown key", keys.Revoke("app", "k_nope"), ErrKeyNotFound},
	}
	for _, c := range cases {
		if !errors.Is(c.err, c.want) {
			t.Errorf("%s: want %v, got %v", c.name, c.want, c.err)
		}
	}
}

func TestKeyLimitPerClient(t *testing.T) {
	keys, _ := newKeys(t)
	for range MaxKeysPerClient {
		if _, err := keys.Create("app", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := keys.Create("app", "", ""); !errors.Is(err, ErrTooManyKeys) {
		t.Errorf("want ErrTooManyKeys, got %v", err)
	}
}

func createErr(s *Keys, client, label string) error {
	_, err := s.Create(client, label, "")
	return err
}

func listErr(s *Keys, client string) error {
	_, err := s.List(client)
	return err
}
