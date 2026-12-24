package rbac

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// fakeChecker models users -> roles -> permissions and answers as the union
// over all roles of the user. It counts calls and records arguments.
type fakeChecker struct {
	userRoles map[string][]string
	rolePerms map[string][]Permission
	err       error
	calls     int
	lastUser  string
	lastPerm  Permission
}

func (f *fakeChecker) UserHasPermission(_ context.Context, userID string, name Permission) (bool, error) {
	f.calls++
	f.lastUser, f.lastPerm = userID, name
	if f.err != nil {
		return false, f.err
	}
	for _, role := range f.userRoles[userID] {
		for _, p := range f.rolePerms[role] {
			if p == name {
				return true, nil
			}
		}
	}
	return false, nil
}

func newFakeChecker() *fakeChecker {
	return &fakeChecker{
		userRoles: map[string][]string{
			"none":     nil,
			"single":   {"a"},
			"multi":    {"a", "b", "c"},
			"overlap":  {"a", "b"},
			"emptyrol": {"empty"},
			"admin":    {"admin"}, // role named admin without mappings
		},
		rolePerms: map[string][]Permission{
			"a": {ContentRead},
			"b": {ContentRead, RolesRead},
			"c": {UsersRolesManage},
		},
	}
}

func TestHasPermissionUnionOverRoles(t *testing.T) {
	svc := NewAuthorizationService(newFakeChecker())
	for _, tc := range []struct {
		user string
		perm Permission
		want bool
	}{
		{"none", ContentRead, false},
		{"emptyrol", ContentRead, false},
		{"admin", ContentRead, false},
		{"admin", UsersRolesManage, false},
		{"single", ContentRead, true},
		{"single", RolesRead, false},
		{"multi", ContentRead, true},
		{"multi", RolesRead, true},
		{"multi", UsersRolesManage, true},
		{"multi", ContentDelete, false},
		{"overlap", ContentRead, true},
		{"overlap", RolesRead, true},
		{"overlap", UsersRolesManage, false},
		{"unknown-user", ContentRead, false},
	} {
		got, err := svc.HasPermission(context.Background(), tc.user, tc.perm)
		if err != nil || got != tc.want {
			t.Errorf("HasPermission(%q, %q) = %v, %v; want %v, nil", tc.user, tc.perm, got, err, tc.want)
		}
	}
}

func TestHasPermissionPassesUserAndPermissionToChecker(t *testing.T) {
	f := newFakeChecker()
	if _, err := NewAuthorizationService(f).HasPermission(context.Background(), "multi", RolesRead); err != nil {
		t.Fatal(err)
	}
	if f.calls != 1 || f.lastUser != "multi" || f.lastPerm != RolesRead {
		t.Fatalf("calls=%d user=%q perm=%q", f.calls, f.lastUser, f.lastPerm)
	}
}

func TestHasPermissionDeniesWithoutDatabaseCall(t *testing.T) {
	f := newFakeChecker()
	f.err = errors.New("must not be reached")
	svc := NewAuthorizationService(f)
	for _, tc := range []struct {
		user string
		perm Permission
	}{
		{"multi", "not.in.catalog"},
		{"multi", ""},
		{"multi", "CONTENT.READ"},
		{"multi", "content.read "},
		{"multi", "*"},
		{"", ContentRead},
	} {
		got, err := svc.HasPermission(context.Background(), tc.user, tc.perm)
		if got || err != nil {
			t.Errorf("HasPermission(%q, %q) = %v, %v; want false, nil", tc.user, tc.perm, got, err)
		}
	}
	if f.calls != 0 {
		t.Fatalf("checker called %d times, want 0", f.calls)
	}
}

func TestHasPermissionCheckerErrorIsWrappedAndNeverFalseNil(t *testing.T) {
	cause := &pgconn.PgError{Code: "08006", Message: "secret SQL text"}
	f := newFakeChecker()
	f.err = fmt.Errorf("query: %w", cause)
	got, err := NewAuthorizationService(f).HasPermission(context.Background(), "multi", ContentRead)
	if got || err == nil {
		t.Fatalf("got %v, %v; want false and an error", got, err)
	}
	var pgErr *pgconn.PgError
	if !errors.Is(err, f.err) || !errors.As(err, &pgErr) || pgErr != cause {
		t.Fatalf("cause not preserved: %v", err)
	}
}

func TestIsCataloged(t *testing.T) {
	for _, def := range Catalog() {
		if !IsCataloged(def.Name) {
			t.Errorf("%q should be cataloged", def.Name)
		}
	}
	for _, p := range []Permission{"", "content", "Content.Read", "admin", "content.read\n"} {
		if IsCataloged(p) {
			t.Errorf("%q should not be cataloged", p)
		}
	}
}

func TestEffectivePermissionsOrderEmptyAndFailure(t *testing.T) {
	f := newFakeChecker()
	svc := NewAuthorizationService(f)
	for _, user := range []string{"none", "emptyrol", "multi", "overlap", "admin", ""} {
		got, err := svc.EffectivePermissions(context.Background(), user)
		if err != nil || got == nil {
			t.Fatal("expected non-nil snapshot")
		}
		index := 0
		for _, def := range Catalog() {
			allowed, err := svc.HasPermission(context.Background(), user, def.Name)
			if err != nil {
				t.Fatal(err)
			}
			if allowed {
				if index >= len(got) || got[index] != string(def.Name) {
					t.Fatal("catalog parity/order mismatch")
				}
				index++
			}
		}
		if index != len(got) {
			t.Fatal("extra grants")
		}
	}
	f.err = errors.New("read failure")
	got, err := svc.EffectivePermissions(context.Background(), "multi")
	if got != nil || !errors.Is(err, f.err) {
		t.Fatal("failure must discard snapshot and preserve cause")
	}
}

type devChecker struct{ dev string }

func (devChecker) UserHasPermission(context.Context, string, Permission) (bool, error) {
	return false, nil
}
func (c devChecker) IsDeveloper(_ context.Context, id string) (bool, error) { return id == c.dev, nil }

func TestIsDeveloperUsesTheCheckerWhenItCanTell(t *testing.T) {
	svc := NewAuthorizationService(devChecker{dev: "u1"})
	if ok, _ := svc.IsDeveloper(context.Background(), "u1"); !ok {
		t.Fatal("developer not recognized")
	}
	if ok, _ := svc.IsDeveloper(context.Background(), "u2"); ok {
		t.Fatal("non-developer recognized")
	}
	if ok, _ := NewAuthorizationService(devChecker{}).IsDeveloper(context.Background(), ""); ok {
		t.Fatal("empty user is developer")
	}
}
