package identity

import (
	"net/url"
	"testing"
)

func TestUserQueryValidation(t *testing.T) {
	for _, raw := range []string{"page=0", "page=-1", "page=1.0", "page=9223372036854775808", "per_page=0", "per_page=101", "active=1", "active=TRUE", "active=", "page=1&page=2", "sort=email", "per_page="} {
		t.Run(raw, func(t *testing.T) {
			q, _ := url.ParseQuery(raw)
			if _, err := ParseUserQuery(q); err == nil {
				t.Fatal("accepted invalid query")
			}
		})
	}
	for _, tc := range []struct {
		raw        string
		page, size int64
		q          string
	}{{"", 1, 20, ""}, {"page=9223372036854775807&per_page=100", 9223372036854775807, 100, ""}, {"q=+_%25%5C+&active=false&page=2&per_page=1", 2, 1, "_%\\"}} {
		t.Run(tc.raw, func(t *testing.T) {
			v, _ := url.ParseQuery(tc.raw)
			q, err := ParseUserQuery(v)
			if err != nil || q.Page != tc.page || q.PerPage != tc.size || q.Q != tc.q {
				t.Fatalf("query=%+v err=%v", q, err)
			}
		})
	}
}
