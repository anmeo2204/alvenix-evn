package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	for name, tc := range map[string]struct {
		args  []string
		ok    bool
		email string
		grant bool
	}{
		"no flags":          {nil, true, "", false},
		"single dash":       {[]string{"-admin-email", "a@example.com"}, true, "a@example.com", true},
		"double dash":       {[]string{"--admin-email", "a@example.com"}, true, "a@example.com", true},
		"equals form":       {[]string{"--admin-email=a@example.com"}, true, "a@example.com", true},
		"raw value kept":    {[]string{"-admin-email", "  You@Example.COM "}, true, "  You@Example.COM ", true},
		"empty value":       {[]string{"-admin-email", ""}, false, "", false},
		"empty equals":      {[]string{"--admin-email="}, false, "", false},
		"blank value":       {[]string{"-admin-email", "   "}, false, "", false},
		"missing value":     {[]string{"-admin-email"}, false, "", false},
		"positional":        {[]string{"extra"}, false, "", false},
		"positional + flag": {[]string{"-admin-email", "a@example.com", "extra"}, false, "", false},
		"unknown flag":      {[]string{"-email", "a@example.com"}, false, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			var stderr bytes.Buffer
			opts, ok := parseArgs(tc.args, &stderr)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v (stderr %q)", ok, tc.ok, stderr.String())
			}
			if !ok {
				if !strings.Contains(stderr.String(), "Usage: rbac-bootstrap") {
					t.Fatalf("usage not printed: %q", stderr.String())
				}
				return
			}
			if opts.adminEmail != tc.email || opts.grantAdmin != tc.grant {
				t.Fatalf("options = %+v", opts)
			}
		})
	}
}
