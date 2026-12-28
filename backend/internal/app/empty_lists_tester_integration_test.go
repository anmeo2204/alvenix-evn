package app

import (
	"encoding/json"
	"net/http"
	"testing"
)

// On an empty schema every list in staff/calendar/roster/rosterreport responses
// must be a present `[]`, never null or a missing key.
func TestEmptyListPayloadsE2E(t *testing.T) {
	env := e2eSetup(t)
	s := env.login(t, env.newRoleUser(t, "empty@example.test", "scheduler", slrPermissions))
	cases := []struct {
		path string
		keys []string // must be exactly []
		arrs []string // seeded/derived rows allowed, but must be a JSON array
	}{
		{"/staff/employees", []string{"items"}, nil},
		{"/calendar/holidays?year=2026", []string{"items"}, nil},
		{"/roster/months/2026/12", []string{"assignments", "off_days"}, []string{"shift_types"}},
		{"/roster/months/2026/12/validate", nil, []string{"violations", "warnings"}},
		{"/roster/swaps?year=2026&month=12", []string{"items"}, nil},
		{"/rosterreport/months/2026/12/stats", nil, nil},
		{"/rosterreport/years/2026/summary", []string{"employees"}, []string{"months"}},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			r := env.do(s, http.MethodGet, c.path, nil).want(t, http.StatusOK)
			var raw json.RawMessage
			r.data(t, &raw)
			if c.keys == nil && c.arrs == nil {
				if string(raw) != "[]" {
					t.Fatalf("data = %s, want []", raw)
				}
				return
			}
			var obj map[string]json.RawMessage
			if err := json.Unmarshal(raw, &obj); err != nil {
				t.Fatalf("data is not an object: %v", err)
			}
			for _, k := range c.keys {
				if v, ok := obj[k]; !ok || string(v) != "[]" {
					t.Errorf("%s: key %q = %q (present=%v), want []", c.path, k, v, ok)
				}
			}
			for _, k := range c.arrs {
				if v := string(obj[k]); len(v) == 0 || v[0] != '[' {
					t.Errorf("%s: key %q = %q, want a JSON array", c.path, k, v)
				}
			}
		})
	}
}
