// Command data-proxy is a read-only, modular HTTP proxy between services and databases.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
)

// defaultConfig is where the Docker image and the systemd unit put the config.
const defaultConfig = "/etc/data-proxy/config.yaml"

const usage = `data-proxy: a read-only HTTP proxy between services and databases.

Usage:
  data-proxy [serve]      [-config FILE]               run the proxy
  data-proxy access       [-config FILE]               show which client may use which module
  data-proxy reset-admin  [-config FILE] [-user NAME]  set a new admin password (and login)
  data-proxy help                                      show this help

Options:
  -config FILE   config file (default ` + defaultConfig + `)
  -user NAME     reset-admin only: new login name (default: keep the current one)

Examples:
  data-proxy -config ./config.yaml
  data-proxy reset-admin -user timofey
  docker compose exec app /data-proxy reset-admin
`

type command struct {
	run     func(cfgPath, user string) error
	hasUser bool // accepts -user
}

var commands = map[string]command{
	"serve":       {run: func(cfg, _ string) error { return serve(cfg) }},
	"access":      {run: func(cfg, _ string) error { return printAccess(cfg) }},
	"reset-admin": {run: resetAdmin, hasUser: true},
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	name := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		name, args = args[0], args[1:]
	}
	if name == "help" {
		fmt.Print(usage)
		return nil
	}
	cmd, ok := commands[name]
	if !ok {
		if guess := closest(name); guess != "" {
			return fmt.Errorf("unknown command %q. Did you mean %q? (see: data-proxy help)", name, guess)
		}
		return fmt.Errorf("unknown command %q (see: data-proxy help)", name)
	}

	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard) // we print our own errors and help
	flags.Usage = func() {}
	cfgPath := flags.String("config", defaultConfig, "")
	var user *string
	if cmd.hasUser {
		user = flags.String("user", "", "")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Print(usage)
			return nil
		}
		return fmt.Errorf("%v (see: data-proxy help)", err)
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected %q: the command must come first, e.g. data-proxy reset-admin -config FILE", flags.Arg(0))
	}

	u := ""
	if user != nil {
		u = *user
	}
	err := cmd.run(*cfgPath, u)
	if errors.Is(err, fs.ErrNotExist) && !fileExists(*cfgPath) {
		return fmt.Errorf("config file %s not found (give its path with -config FILE)", *cfgPath)
	}
	return err
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// closest returns the command name within 2 typos of name, or "".
func closest(name string) string {
	for c := range commands {
		if distance(name, c) <= 2 {
			return c
		}
	}
	return ""
}

// distance counts the single-letter edits that turn a into b.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := []int{i}
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur = append(cur, min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost))
		}
		prev = cur
	}
	return prev[len(b)]
}
