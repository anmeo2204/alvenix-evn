package seeders

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestByName(t *testing.T) {
	for _, name := range []string{"", DatabaseSeeder, UserSeeder, RoleSeeder} {
		fn, err := ByName(name)
		if err != nil || fn == nil {
			t.Fatalf("ByName(%q) err=%v nil=%v", name, err, fn == nil)
		}
	}
	if _, err := ByName("MissingSeeder"); err == nil {
		t.Fatal("unknown seeder accepted")
	}
}

type recordingExecer struct{ calls int }

func (r *recordingExecer) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	r.calls++
	return pgconn.CommandTag{}, nil
}

// Fail closed: no write is attempted without a policy-compliant password.
func TestUserFailsClosedBeforeWrite(t *testing.T) {
	for name, password := range map[string]string{
		"missing":   "",
		"too short": "short-password",
		"too long":  strings.Repeat("x", 129),
		"not utf8":  string([]byte{0xff, 0xfe, 0xfd, 0xfc, 0xfb, 0xfa, 0xf9, 0xf8, 0xf7, 0xf6, 0xf5, 0xf4, 0xf3, 0xf2, 0xf1}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(PasswordEnv, password)
			db := &recordingExecer{}
			err := User(context.Background(), db)
			if err == nil || db.calls != 0 {
				t.Fatalf("err = %v, writes = %d", err, db.calls)
			}
			if password != "" && strings.Contains(err.Error(), password) {
				t.Fatal("error leaks the password")
			}
			if err := Database(context.Background(), db); err == nil || db.calls != 0 {
				t.Fatalf("DatabaseSeeder wrote before failing: err=%v writes=%d", err, db.calls)
			}
		})
	}
}

func TestUserValidPasswordWritesOnce(t *testing.T) {
	t.Setenv(PasswordEnv, "a-valid-test-only-password")
	db := &recordingExecer{}
	if err := User(context.Background(), db); err != nil || db.calls != 1 {
		t.Fatalf("err = %v, writes = %d", err, db.calls)
	}
}
