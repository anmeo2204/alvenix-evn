package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	for name, tc := range map[string]struct {
		args  []string
		ok    bool
		class string
	}{
		"no flags":          {nil, true, ""},
		"database seeder":   {[]string{"-class", "DatabaseSeeder"}, true, "DatabaseSeeder"},
		"user seeder":       {[]string{"--class", "UserSeeder"}, true, "UserSeeder"},
		"role seeder":       {[]string{"--class=RoleSeeder"}, true, "RoleSeeder"},
		"trimmed class":     {[]string{"-class", "  UserSeeder  "}, true, "UserSeeder"},
		"empty value":       {[]string{"-class", ""}, false, ""},
		"blank value":       {[]string{"-class", "   "}, false, ""},
		"unknown class":     {[]string{"-class", "MissingSeeder"}, false, ""},
		"positional":        {[]string{"extra"}, false, ""},
		"positional + flag": {[]string{"-class", "UserSeeder", "extra"}, false, ""},
		"unknown flag":      {[]string{"-email", "a@example.com"}, false, ""},
		"wipe with class":   {[]string{"-wipe", "-class", "UserSeeder"}, false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			var stderr bytes.Buffer
			opts, ok := parseArgs(tc.args, &stderr)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v (stderr %q)", ok, tc.ok, stderr.String())
			}
			if !ok {
				if !strings.Contains(stderr.String(), "Usage: db-seed") {
					t.Fatalf("usage not printed: %q", stderr.String())
				}
				return
			}
			if opts.class != tc.class {
				t.Fatalf("class = %q, want %q", opts.class, tc.class)
			}
		})
	}
}

func TestGuardEnvironment(t *testing.T) {
	const local = "postgres://u@127.0.0.1:5432/golang_core_dev?sslmode=disable"
	for name, tc := range map[string]struct {
		env    map[string]string
		url    string
		wantOK bool
	}{
		"development":        {map[string]string{"APP_ENV": "development"}, local, true},
		"test":               {map[string]string{"APP_ENV": "test"}, "postgres://u@127.0.0.1:5432/golang_core_test", true},
		"localhost":          {map[string]string{"APP_ENV": "development"}, "postgres://u@localhost/golang_core_dev", true},
		"unix socket":        {map[string]string{"APP_ENV": "development"}, "postgres://u@/golang_core_dev?host=/tmp", true},
		"ipv6 loopback":      {map[string]string{"APP_ENV": "development"}, "postgres://u@[::1]/golang_core_dev", true},
		"production":         {map[string]string{"APP_ENV": "production"}, local, false},
		"missing":            {map[string]string{}, local, false},
		"empty":              {map[string]string{"APP_ENV": ""}, local, false},
		"unknown":            {map[string]string{"APP_ENV": "staging"}, local, false},
		"case variant":       {map[string]string{"APP_ENV": "Development"}, local, false},
		"remote host":        {map[string]string{"APP_ENV": "development"}, "postgres://u@db.example.com/golang_core_dev", false},
		"remote fallback":    {map[string]string{"APP_ENV": "development"}, "postgres://u@127.0.0.1,db.example.com/golang_core_dev", false},
		"wrong db name":      {map[string]string{"APP_ENV": "development"}, "postgres://u@127.0.0.1/app_production", false},
		"test needs test db": {map[string]string{"APP_ENV": "test"}, local, false},
		"test db":            {map[string]string{"APP_ENV": "test"}, "postgres://u@127.0.0.1/golang_core_test", true},
		"unparsable":         {map[string]string{"APP_ENV": "development"}, "not a url", false},
	} {
		t.Run(name, func(t *testing.T) {
			lookup := func(k string) (string, bool) { v, ok := tc.env[k]; return v, ok }
			err := guardEnvironment(lookup, tc.url)
			if (err == nil) != tc.wantOK {
				t.Fatalf("err = %v, want ok = %v", err, tc.wantOK)
			}
			if err != nil && (strings.Contains(err.Error(), "example.com") || strings.Contains(err.Error(), "postgres://")) {
				t.Fatalf("error leaks connection details: %q", err)
			}
		})
	}
}

func TestCheckServer(t *testing.T) {
	for name, tc := range map[string]struct {
		env, db, addr string
		wantOK        bool
	}{
		"dev tcp loopback": {"development", "golang_core_dev", "127.0.0.1", true},
		"dev unix socket":  {"development", "golang_core_dev", "", true},
		"ipv6 loopback":    {"development", "golang_core_dev", "::1", true},
		"remote server":    {"development", "golang_core_dev", "10.0.0.5", false},
		"wrong database":   {"development", "app_production", "127.0.0.1", false},
		"test env":         {"test", "golang_core_test", "127.0.0.1", true},
		"env mismatch":     {"test", "golang_core_dev", "127.0.0.1", false},
		"unknown env":      {"", "golang_core_dev", "127.0.0.1", false},
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkServer(tc.env, tc.db, tc.addr); (err == nil) != tc.wantOK {
				t.Fatalf("err = %v, want ok = %v", err, tc.wantOK)
			}
		})
	}
}

func TestParseArgsWipe(t *testing.T) {
	opts, ok := parseArgs([]string{"-wipe"}, io.Discard)
	if !ok || !opts.wipe || opts.class != "" {
		t.Fatalf("got %+v %v", opts, ok)
	}
	if opts, _ := parseArgs(nil, io.Discard); opts.wipe {
		t.Fatal("wipe without the flag")
	}
}
