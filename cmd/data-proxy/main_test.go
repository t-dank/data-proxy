package main

import (
	"strings"
	"testing"
)

func TestCommandLineErrors(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"unknown command", []string{"keygen"}, `unknown command "keygen"`},
		{"typo gets a suggestion", []string{"assess"}, `Did you mean "access"?`},
		{"command after flags", []string{"-config", "x.yaml", "reset-admin"}, `unexpected "reset-admin"`},
		{"-user on a command without it", []string{"access", "-user", "x"}, "flag provided but not defined: -user"},
		{"missing config file", []string{"access", "-config", "/nope/config.yaml"}, "config file /nope/config.yaml not found"},
	}
	for _, c := range cases {
		err := run(c.args)
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%s: want error containing %q, got %v", c.name, c.wantErr, err)
		}
	}
}

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"-h"}, {"reset-admin", "-h"}} {
		if err := run(args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
}
