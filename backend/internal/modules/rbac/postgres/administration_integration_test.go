package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/administrationhttp"
	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/modules/identity/managementpg"
	identitypg "golang-core/backend/internal/modules/identity/postgres"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/management"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const accountPassword = "An administration test password 🔐"

type administrationFixture struct {
	ctx           context.Context
	pool          *pgxpool.Pool
	actor, target identity.User
	actorCtx      context.Context
	login         *identity.Service
	users         *identity.AdministrationService
}

func newAdministration(t *testing.T) administrationFixture {
	t.Helper()
	ctx, pool := newDB(t)
	login := identity.NewService(identitypg.New(pool), time.Hour)
	actor, err := login.CreateUser(ctx, "actor@example.test", accountPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err = rbac.NewService(New(pool)).SyncAndGrantAdmin(ctx, actor.Email); err != nil {
		t.Fatal(err)
	}
	_, raw, err := login.Login(ctx, actor.Email, accountPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := login.Authenticate(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	target, err := login.CreateUser(ctx, "target@example.test", accountPassword)
	if err != nil {
		t.Fatal(err)
	}
	return administrationFixture{ctx, pool, actor, target, identity.WithPrincipal(ctx, p), login, identity.NewAdministrationService(identitypg.New(pool))}
}
func mustAwait[T any](t *testing.T, ctx context.Context, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-ctx.Done():
		t.Fatal("barrier deadline exceeded")
		var zero T
		return zero
	}
}

// Query tracing supplies barriers around real PostgreSQL locks, without test
// hooks in production. Deadlines bound failure; no sleeps decide the outcome.
type queryTraceKey struct{}
type queryTrace struct {
	match   func(string) bool
	started chan uint32
	locked  chan struct{}
	release chan struct{}
	stop    <-chan struct{}
	once    sync.Once
}

func (q *queryTrace) TraceQueryStart(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if q.match(d.SQL) {
		if q.started != nil {
			select {
			case q.started <- c.PgConn().PID():
			case <-ctx.Done():
			default:
			}
		}
		return context.WithValue(ctx, queryTraceKey{}, true)
	}
	return ctx
}
func (q *queryTrace) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	if yes, _ := ctx.Value(queryTraceKey{}).(bool); yes && d.Err == nil && q.locked != nil {
		q.once.Do(func() {
			close(q.locked)
			select {
			case <-q.release:
			case <-ctx.Done():
			case <-q.stop:
			}
		})
	}
}

func TestQueryTraceReleaseBarrier(t *testing.T) {
	for _, exit := range []string{"release", "query cancellation", "cleanup cancellation"} {
		t.Run(exit, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			stop := make(chan struct{})
			q := &queryTrace{locked: make(chan struct{}), release: make(chan struct{}), stop: stop}
			done := make(chan struct{})
			go func() {
				q.TraceQueryEnd(context.WithValue(ctx, queryTraceKey{}, true), nil, pgx.TraceQueryEndData{})
				close(done)
			}()
			mustAwait(t, ctx, q.locked)
			select {
			case <-done:
				t.Fatal("query continued before release or cancellation")
			case <-time.After(20 * time.Millisecond):
			}
			switch exit {
			case "release":
				close(q.release)
			case "query cancellation":
				cancel()
			case "cleanup cancellation":
				close(stop)
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("query barrier did not terminate")
			}
		})
	}
}

func tracedPool(t *testing.T, ctx context.Context, pool *pgxpool.Pool, trace *queryTrace) *pgxpool.Pool {
	t.Helper()
	// Bound the barrier even if a caller supplies a context without a deadline.
	// Cancel before Close: an early Fatal may leave a connection held in tracing.
	barrierCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	trace.stop = barrierCtx.Done()
	cfg := pool.Config()
	cfg.ConnConfig.Tracer = trace
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		cancel()
		t.Fatal("traced pool failed")
	}
	t.Cleanup(func() {
		cancel()
		p.Close()
	})
	return p
}
func adminLockSQL(sql string) bool {
	return strings.Contains(sql, "SELECT id::text FROM roles WHERE is_system AND lower(name)='admin' FOR UPDATE")
}
func waitBlocked(t *testing.T, ctx context.Context, pool *pgxpool.Pool, pid uint32) {
	t.Helper()
	for {
		var blocked bool
		if err := pool.QueryRow(ctx, `SELECT cardinality(pg_blocking_pids($1))>0`, pid).Scan(&blocked); err != nil {
			t.Fatal("lock wait observation failed")
		}
		if blocked {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("writer never waited on lock")
		default:
			runtime.Gosched()
		}
	}
}

type loginResult struct {
	raw string
	err error
}
type pausedLogin struct {
	identity.Repository
	verified chan struct{}
	resume   chan struct{}
}

func (p *pausedLogin) ReplaceSession(ctx context.Context, s *identity.Session, old *[32]byte) error {
	close(p.verified)
	select {
	case <-p.resume:
	case <-ctx.Done():
		return ctx.Err()
	}
	return p.Repository.ReplaceSession(ctx, s, old)
}

type rollbackAdministration struct {
	identity.AdministrationRepository
	written chan struct{}
	resume  chan struct{}
}

var forcedRollback = errors.New("forced transaction rollback")

func (r *rollbackAdministration) InAdministrationTx(ctx context.Context, id string, perms []string, fn func(identity.AdministrationTx) error) error {
	return r.AdministrationRepository.InAdministrationTx(ctx, id, perms, func(tx identity.AdministrationTx) error {
		if err := fn(tx); err != nil {
			return err
		}
		close(r.written)
		select {
		case <-r.resume:
		case <-ctx.Done():
			return ctx.Err()
		}
		return forcedRollback
	})
}
func mutation(t *testing.T, f administrationFixture, svc *identity.AdministrationService, kind string) error {
	t.Helper()
	switch kind {
	case "email":
		email := "changed@example.test"
		_, err := svc.Patch(f.actorCtx, f.target.ID, identity.UserPatch{Email: &email})
		return err
	case "password":
		return svc.Password(f.actorCtx, f.target.ID, accountPassword+" changed")
	case "deactivate", "aba":
		active := false
		_, err := svc.Patch(f.actorCtx, f.target.ID, identity.UserPatch{Active: &active})
		if err != nil || kind == "deactivate" {
			return err
		}
		active = true
		_, err = svc.Patch(f.actorCtx, f.target.ID, identity.UserPatch{Active: &active})
		return err
	default:
		return svc.Revoke(f.actorCtx, f.target.ID)
	}
}
func freshLogin(t *testing.T, f administrationFixture, kind string) {
	t.Helper()
	email, password := f.target.Email, accountPassword
	if kind == "email" {
		email = "changed@example.test"
	}
	if kind == "password" {
		password += " changed"
	}
	if kind == "deactivate" {
		active := true
		if _, err := f.users.Patch(f.actorCtx, f.target.ID, identity.UserPatch{Active: &active}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := f.login.Login(f.ctx, email, password, ""); err != nil {
		t.Fatal("fresh credentials cannot login")
	}
}
func requireNoSessions(t *testing.T, f administrationFixture) {
	t.Helper()
	if n := count(t, f.ctx, f.pool, "sessions WHERE user_id='"+f.target.ID+"'"); n != 0 {
		t.Fatalf("stale sessions=%d", n)
	}
}

func TestIntegrationAdministrationLoginFence(t *testing.T) {
	for _, kind := range []string{"email", "password", "deactivate", "revoke", "aba"} {
		for _, order := range []string{"mutation-first", "login-first", "mutation-rollback"} {
			t.Run(kind+"/"+order, func(t *testing.T) {
				f := newAdministration(t)
				// Start with an existing session so rollback must preserve it.
				_, oldRaw, err := f.login.Login(f.ctx, f.target.Email, accountPassword, "")
				if err != nil {
					t.Fatal(err)
				}
				if order == "login-first" {
					trace := &queryTrace{match: func(sql string) bool { return strings.Contains(sql, "SELECT active,auth_generation,email FROM users") }, locked: make(chan struct{}), release: make(chan struct{})}
					login := identity.NewService(identitypg.New(tracedPool(t, f.ctx, f.pool, trace)), time.Hour)
					result := make(chan loginResult, 1)
					go func() {
						_, raw, err := login.Login(f.ctx, f.target.Email, accountPassword, "")
						result <- loginResult{raw, err}
					}()
					mustAwait(t, f.ctx, trace.locked)
					mutationTrace := &queryTrace{match: func(sql string) bool {
						return strings.Contains(sql, "SELECT id::text FROM users WHERE id=$1::uuid FOR UPDATE")
					}, started: make(chan uint32, 2)}
					writer := identity.NewAdministrationService(identitypg.New(tracedPool(t, f.ctx, f.pool, mutationTrace)))
					done := make(chan error, 1)
					go func() { done <- mutation(t, f, writer, kind) }()
					// The actor row may be visited first. Both queries use this connection PID.
					pid := mustAwait(t, f.ctx, mutationTrace.started)
					waitBlocked(t, f.ctx, f.pool, pid)
					close(trace.release)
					issued := mustAwait(t, f.ctx, result)
					if issued.err != nil {
						t.Fatal(issued.err)
					}
					if err = mustAwait(t, f.ctx, done); err != nil {
						t.Fatal(err)
					}
					if _, err = f.login.Authenticate(f.ctx, issued.raw); err == nil {
						t.Fatal("issued session survived later mutation")
					}
				} else {
					pause := &pausedLogin{Repository: identitypg.New(f.pool), verified: make(chan struct{}), resume: make(chan struct{})}
					login := identity.NewService(pause, time.Hour)
					result := make(chan loginResult, 1)
					go func() {
						_, raw, err := login.Login(f.ctx, f.target.Email, accountPassword, "")
						result <- loginResult{raw, err}
					}()
					mustAwait(t, f.ctx, pause.verified)
					if order == "mutation-rollback" {
						// ABA is two commits, so force rollback of its deactivation transaction.
						rollbackKind := kind
						if kind == "aba" {
							rollbackKind = "deactivate"
						}
						rollback := &rollbackAdministration{AdministrationRepository: identitypg.New(f.pool), written: make(chan struct{}), resume: make(chan struct{})}
						done := make(chan error, 1)
						go func() { done <- mutation(t, f, identity.NewAdministrationService(rollback), rollbackKind) }()
						mustAwait(t, f.ctx, rollback.written)
						close(rollback.resume)
						if err = mustAwait(t, f.ctx, done); err == nil {
							t.Fatal("forced rollback committed")
						}
						if _, err = f.login.Authenticate(f.ctx, oldRaw); err != nil {
							t.Fatal("rollback lost old session")
						}
						close(pause.resume)
						issued := mustAwait(t, f.ctx, result)
						if issued.err != nil {
							t.Fatal("rollback invalidated original credentials")
						}
						u, err := f.users.Detail(f.ctx, f.target.ID)
						if err != nil || u.Email != f.target.Email || !u.Active {
							t.Fatal("partial public state after rollback")
						}
						return
					}
					if err = mutation(t, f, f.users, kind); err != nil {
						t.Fatal(err)
					}
					close(pause.resume)
					issued := mustAwait(t, f.ctx, result)
					mgmtKind(t, issued.err, apperror.Unauthorized)
					if issued.raw != "" {
						t.Fatal("failed login returned token")
					}
				}
				requireNoSessions(t, f)
				freshLogin(t, f, kind)
			})
		}
	}
}

// gatedManagement pauses after all service writes but before transaction commit.
type gatedManagement struct {
	*Repository
	written  chan struct{}
	resume   chan struct{}
	rollback bool
}

func (g *gatedManagement) InMutationTx(ctx context.Context, target string, p []rbac.Permission, fn func(management.Tx) error) error {
	return g.Repository.InMutationTx(ctx, target, p, func(tx management.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		close(g.written)
		select {
		case <-g.resume:
		case <-ctx.Done():
			return ctx.Err()
		}
		if g.rollback {
			return forcedRollback
		}
		return nil
	})
}
func TestIntegrationAdministrationSharedLastAdmin(t *testing.T) {
	for _, pair := range [][2]string{{"status", "status"}, {"status", "roles"}, {"roles", "roles"}} {
		for _, reverse := range []bool{false, true} {
			for _, rollback := range []bool{false, true} {
				t.Run(fmt.Sprintf("%v/reverse=%v/rollback=%v", pair, reverse, rollback), func(t *testing.T) {
					f := newAdministration(t)
					a := mgmtAdminUser(t, f.ctx, f.pool, "a@example.test", true)
					b := mgmtAdminUser(t, f.ctx, f.pool, "b@example.test", true)
					// Independent manager retains authority while exactly two other users hold admin.
					role := insertRole(t, f.ctx, f.pool, "manager", false)
					for _, p := range []string{"users.manage", "users.roles.manage", "roles.manage"} {
						mapRole(t, f.ctx, f.pool, role, p)
					}
					grantRole(t, f.ctx, f.pool, f.actor.ID, role)
					exec(t, f.ctx, f.pool, `DELETE FROM user_roles WHERE user_id=$1::uuid AND role_id=$2::uuid`, f.actor.ID, mgmtRoleID(t, f.ctx, f.pool, "admin"))
					targets := []string{a, b}
					kinds := []string{pair[0], pair[1]}
					if reverse {
						targets[0], targets[1] = targets[1], targets[0]
						kinds[0], kinds[1] = kinds[1], kinds[0]
					}
					// Seed sessions to verify a losing/rolled-back status write preserves them.
					for _, id := range targets {
						mgmtPrincipal(t, f.ctx, f.pool, id)
					}
					firstTrace := &queryTrace{match: adminLockSQL, locked: make(chan struct{}), release: make(chan struct{})}
					firstPool := tracedPool(t, f.ctx, f.pool, firstTrace)
					secondTrace := &queryTrace{match: adminLockSQL, started: make(chan uint32, 1)}
					secondPool := tracedPool(t, f.ctx, f.pool, secondTrace)
					action := func(pool *pgxpool.Pool, id, kind string, first bool) error {
						if kind == "status" {
							var repo identity.AdministrationRepository = identitypg.New(pool)
							if first && rollback {
								g := &rollbackAdministration{AdministrationRepository: repo, written: make(chan struct{}), resume: make(chan struct{})}
								close(g.resume)
								repo = g
							}
							active := false
							_, err := identity.NewAdministrationService(repo).Patch(f.actorCtx, id, identity.UserPatch{Active: &active})
							return err
						}
						var repo management.Repository = New(pool)
						if first && rollback {
							g := &gatedManagement{Repository: New(pool), written: make(chan struct{}), resume: make(chan struct{}), rollback: true}
							close(g.resume)
							repo = g
						}
						_, err := management.NewService(repo).ReplaceUserRoles(f.actorCtx, f.actor.ID, id, []string{})
						return err
					}
					done1 := make(chan error, 1)
					go func() { done1 <- action(firstPool, targets[0], kinds[0], true) }()
					mustAwait(t, f.ctx, firstTrace.locked)
					done2 := make(chan error, 1)
					go func() { done2 <- action(secondPool, targets[1], kinds[1], false) }()
					pid := mustAwait(t, f.ctx, secondTrace.started)
					waitBlocked(t, f.ctx, f.pool, pid)
					close(firstTrace.release)
					err1, err2 := mustAwait(t, f.ctx, done1), mustAwait(t, f.ctx, done2)
					if rollback {
						if err1 == nil || err2 != nil {
							t.Fatalf("rollback results=%v/%v", err1, err2)
						}
					} else {
						if err1 != nil {
							t.Fatal(err1)
						}
						mgmtKind(t, err2, apperror.Conflict)
					}
					if n := count(t, f.ctx, f.pool, `users u JOIN user_roles ur ON ur.user_id=u.id JOIN roles r ON r.id=ur.role_id WHERE u.active AND r.is_system AND lower(r.name)='admin'`); n != 1 {
						t.Fatalf("active admins=%d", n)
					}
					preserved := targets[1]
					if rollback {
						preserved = targets[0]
					}
					var active bool
					var gen int64
					if err := f.pool.QueryRow(f.ctx, `SELECT active,auth_generation FROM users WHERE id=$1::uuid`, preserved).Scan(&active, &gen); err != nil || !active || gen != 0 {
						t.Fatal("loser/rollback state changed")
					}
					if count(t, f.ctx, f.pool, "sessions WHERE user_id='"+preserved+"'") != 1 {
						t.Fatal("loser/rollback sessions changed")
					}
				})
			}
		}
	}
}

func TestIntegrationAdministrationLiveAuthorizationRaces(t *testing.T) {
	for _, change := range []string{"actor-role-loss", "actor-permission-loss", "actor-inactive", "actor-session-revoked", "actor-session-expired", "target-developer"} {
		for _, order := range []string{"change-first", "action-first", "change-rollback"} {
			t.Run(change+"/"+order, func(t *testing.T) {
				f := newAdministration(t)
				revoker := mgmtAdminUser(t, f.ctx, f.pool, "revoker@example.test", true)
				revokerCtx := mgmtPrincipal(t, f.ctx, f.pool, revoker)
				role := insertRole(t, f.ctx, f.pool, "credential-manager", false)
				mapRole(t, f.ctx, f.pool, role, "users.credentials.manage")
				grantRole(t, f.ctx, f.pool, f.actor.ID, role)
				// Give the action actor only its custom permission, leaving the revoker admin.
				exec(t, f.ctx, f.pool, `DELETE FROM user_roles WHERE user_id=$1::uuid AND role_id=$2::uuid`, f.actor.ID, mgmtRoleID(t, f.ctx, f.pool, "admin"))
				developer := insertRole(t, f.ctx, f.pool, "DeVeLoPeR", false)
				firstTrace := &queryTrace{match: adminLockSQL, locked: make(chan struct{}), release: make(chan struct{})}
				firstPool := tracedPool(t, f.ctx, f.pool, firstTrace)
				secondTrace := &queryTrace{match: adminLockSQL, started: make(chan uint32, 1)}
				secondPool := tracedPool(t, f.ctx, f.pool, secondTrace)
				action := func(pool *pgxpool.Pool) error {
					email := "action@example.test"
					_, err := identity.NewAdministrationService(identitypg.New(pool)).Patch(f.actorCtx, f.target.ID, identity.UserPatch{Email: &email})
					return err
				}
				mutate := func(pool *pgxpool.Pool, rollback bool) error {
					tx, err := pool.Begin(f.ctx)
					if err != nil {
						return err
					}
					defer tx.Rollback(f.ctx)
					target := f.actor.ID
					if change == "target-developer" {
						target = f.target.ID
					}
					if err = managementpg.Lock(revokerCtx, tx, target); err != nil {
						return err
					}
					switch change {
					case "actor-role-loss":
						_, err = tx.Exec(f.ctx, `DELETE FROM user_roles WHERE user_id=$1::uuid`, f.actor.ID)
					case "actor-permission-loss":
						_, err = tx.Exec(f.ctx, `DELETE FROM role_permissions WHERE role_id=$1::uuid`, role)
					case "actor-inactive":
						_, err = tx.Exec(f.ctx, `UPDATE users SET active=false,auth_generation=auth_generation+1 WHERE id=$1::uuid`, f.actor.ID)
						if err == nil {
							_, err = tx.Exec(f.ctx, `DELETE FROM sessions WHERE user_id=$1::uuid`, f.actor.ID)
						}
					case "actor-session-expired":
						_, err = tx.Exec(f.ctx, `UPDATE sessions SET created_at=clock_timestamp()-interval '2 hours', expires_at=clock_timestamp()-interval '1 hour' WHERE user_id=$1::uuid`, f.actor.ID)
					case "actor-session-revoked":
						_, err = tx.Exec(f.ctx, `UPDATE users SET auth_generation=auth_generation+1 WHERE id=$1::uuid`, f.actor.ID)
						if err == nil {
							_, err = tx.Exec(f.ctx, `DELETE FROM sessions WHERE user_id=$1::uuid`, f.actor.ID)
						}
					case "target-developer":
						_, err = tx.Exec(f.ctx, `INSERT INTO user_roles(user_id,role_id) VALUES($1::uuid,$2::uuid)`, f.target.ID, developer)
					}
					if err != nil {
						return err
					}
					if rollback {
						return forcedRollback
					}
					return tx.Commit(f.ctx)
				}
				first, second := make(chan error, 1), make(chan error, 1)
				if order == "action-first" {
					go func() { first <- action(firstPool) }()
				} else {
					go func() { first <- mutate(firstPool, order == "change-rollback") }()
				}
				mustAwait(t, f.ctx, firstTrace.locked)
				if order == "action-first" {
					go func() { second <- mutate(secondPool, false) }()
				} else {
					go func() { second <- action(secondPool) }()
				}
				pid := mustAwait(t, f.ctx, secondTrace.started)
				waitBlocked(t, f.ctx, f.pool, pid)
				close(firstTrace.release)
				err1, err2 := mustAwait(t, f.ctx, first), mustAwait(t, f.ctx, second)
				if order == "change-first" {
					if err1 != nil {
						t.Fatal(err1)
					}
					kind := apperror.Forbidden
					if change == "actor-inactive" || change == "actor-session-revoked" || change == "actor-session-expired" {
						kind = apperror.Unauthorized
					}
					mgmtKind(t, err2, kind)
				} else if order == "change-rollback" {
					if err1 == nil || err2 != nil {
						t.Fatalf("rollback=%v action=%v", err1, err2)
					}
				} else if err1 != nil || err2 != nil {
					t.Fatalf("action=%v change=%v", err1, err2)
				}
				u, err := f.users.Detail(f.ctx, f.target.ID)
				if err != nil {
					t.Fatal(err)
				}
				expected := f.target.Email
				if order != "change-first" {
					expected = "action@example.test"
				}
				if u.Email != expected {
					t.Fatal("incorrect authorization linearization or partial target state")
				}
			})
		}
	}
}

func TestIntegrationAdministrationReadAndAtomicLifecycle(t *testing.T) {
	f := newAdministration(t)
	created, err := f.users.Create(f.actorCtx, " New@Example.Test ", accountPassword)
	if err != nil || !created.Active || created.ManagementProtected || created.Email != "new@example.test" {
		t.Fatal("invalid creation")
	}
	if count(t, f.ctx, f.pool, "user_roles WHERE user_id='"+created.ID+"'") != 0 {
		t.Fatal("creation assigned authority")
	}
	insertUser(t, f.ctx, f.pool, "inactive@example.test", false)
	// Literal wildcard search, stable tie ordering, exact UUID, active filter and overflow totals.
	exec(t, f.ctx, f.pool, `UPDATE users SET created_at='2026-01-01T00:00:00Z'`)
	wildcard := insertUser(t, f.ctx, f.pool, "wild_%\\@example.test", true)
	for _, tc := range []struct {
		q     string
		total int64
	}{{"_%\\", 1}, {strings.ToUpper(wildcard), 1}, {"not-found", 0}, {"EXAMPLE.TEST", 5}} {
		q := identity.UserQuery{Q: tc.q, Page: 1, PerPage: 100}
		page, err := f.users.List(f.ctx, q)
		if err != nil || page.Pagination.Total != tc.total {
			t.Fatalf("search=%q total=%d err=%v", tc.q, page.Pagination.Total, err)
		}
		q.Page = 9223372036854775807
		page, err = f.users.List(f.ctx, q)
		if err != nil || len(page.Items) != 0 || page.Items == nil || page.Pagination.Total != tc.total {
			t.Fatal("overflow pagination lost total")
		}
	}
	inactiveFilter := false
	filtered, filterErr := f.users.List(f.ctx, identity.UserQuery{Active: &inactiveFilter, Page: 1, PerPage: 20})
	if filterErr != nil || filtered.Pagination.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0].Active {
		t.Fatal("active filter mismatch")
	}

	page, err := f.users.List(f.ctx, identity.UserQuery{Page: 1, PerPage: 100})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(page.Items); i++ {
		a, b := page.Items[i-1], page.Items[i]
		if a.CreatedAt.Before(b.CreatedAt) || (a.CreatedAt.Equal(b.CreatedAt) && a.ID < b.ID) {
			t.Fatal("unstable order")
		}
	}
	_, raw, err := f.login.Login(f.ctx, f.target.Email, accountPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	before, err := f.users.Detail(f.ctx, f.target.ID)
	if err != nil {
		t.Fatal(err)
	}
	unchanged := " TARGET@EXAMPLE.TEST "
	if _, err = f.users.Patch(f.actorCtx, f.target.ID, identity.UserPatch{Email: &unchanged}); err != nil {
		t.Fatal(err)
	}
	if _, err = f.login.Authenticate(f.ctx, raw); err != nil {
		t.Fatal("unchanged email revoked session")
	}
	duplicate := created.Email
	inactive := false
	_, err = f.users.Patch(f.actorCtx, f.target.ID, identity.UserPatch{Email: &duplicate, Active: &inactive})
	mgmtKind(t, err, apperror.Conflict)
	after, err := f.users.Detail(f.ctx, f.target.ID)
	if err != nil || after != before {
		t.Fatal("duplicate mixed PATCH partially committed")
	}
	if _, err = f.login.Authenticate(f.ctx, raw); err != nil {
		t.Fatal("duplicate PATCH lost session")
	}
	if err = f.users.Revoke(f.actorCtx, f.target.ID); err != nil {
		t.Fatal(err)
	}
	after, err = f.users.Detail(f.ctx, f.target.ID)
	if err != nil || after != before {
		t.Fatal("revoke changed public fields")
	}
	requireNoSessions(t, f)
	if err = f.users.Revoke(f.actorCtx, f.target.ID); err != nil {
		t.Fatal("idempotent revoke failed")
	}
	if err = f.users.Revoke(f.actorCtx, f.actor.ID); err != nil {
		t.Fatal("self revoke denied")
	}
	p, _ := identity.PrincipalFromContext(f.actorCtx)
	if _, err = identitypg.New(f.pool).SessionByHash(f.ctx, p.SessionHash); !errors.Is(err, identity.ErrNotFound) {
		t.Fatal("self revoke preserved current session")
	}
	// A missing serialization row fails closed without attempting bootstrap.
	exec(t, f.ctx, f.pool, `DELETE FROM roles WHERE is_system AND lower(name)='admin'`)
	_, err = f.users.Create(f.actorCtx, "denied@example.test", accountPassword)
	mgmtKind(t, err, apperror.Conflict)
	if count(t, f.ctx, f.pool, "users WHERE email='denied@example.test'") != 0 {
		t.Fatal("missing admin row allowed writes")
	}
}

func TestIntegrationAdministrationHeldAndAssignedRaces(t *testing.T) {
	for _, kind := range []string{"held", "assigned"} {
		for _, order := range []string{"assignment-first", "action-first", "assignment-rollback"} {
			t.Run(kind+"/"+order, func(t *testing.T) {
				f := newAdministration(t)
				revoker := mgmtAdminUser(t, f.ctx, f.pool, "revoker@example.test", true)
				revokerCtx := mgmtPrincipal(t, f.ctx, f.pool, revoker)
				role := insertRole(t, f.ctx, f.pool, "support", false)
				mapRole(t, f.ctx, f.pool, role, "content.read")
				firstTrace := &queryTrace{match: adminLockSQL, locked: make(chan struct{}), release: make(chan struct{})}
				firstPool := tracedPool(t, f.ctx, f.pool, firstTrace)
				secondTrace := &queryTrace{match: adminLockSQL, started: make(chan uint32, 1)}
				secondPool := tracedPool(t, f.ctx, f.pool, secondTrace)
				action := func(pool *pgxpool.Pool) error {
					svc := management.NewService(New(pool))
					if kind == "assigned" {
						return svc.DeleteRole(f.actorCtx, role)
					}
					_, err := svc.ReplaceRolePermissions(f.actorCtx, f.actor.ID, role, []string{"content.update"})
					return err
				}
				assign := func(pool *pgxpool.Pool, rollback bool) error {
					var repo management.Repository = New(pool)
					if rollback {
						g := &gatedManagement{Repository: New(pool), written: make(chan struct{}), resume: make(chan struct{}), rollback: true}
						close(g.resume)
						repo = g
					}
					target := f.target.ID
					ids := []string{role}
					if kind == "held" {
						target = f.actor.ID
						ids = append(ids, mgmtRoleID(t, f.ctx, f.pool, "admin"))
					}
					_, err := management.NewService(repo).ReplaceUserRoles(revokerCtx, revoker, target, ids)
					return err
				}
				first, second := make(chan error, 1), make(chan error, 1)
				if order == "action-first" {
					go func() { first <- action(firstPool) }()
				} else {
					go func() { first <- assign(firstPool, order == "assignment-rollback") }()
				}
				mustAwait(t, f.ctx, firstTrace.locked)
				if order == "action-first" {
					go func() { second <- assign(secondPool, false) }()
				} else {
					go func() { second <- action(secondPool) }()
				}
				pid := mustAwait(t, f.ctx, secondTrace.started)
				waitBlocked(t, f.ctx, f.pool, pid)
				close(firstTrace.release)
				err1, err2 := mustAwait(t, f.ctx, first), mustAwait(t, f.ctx, second)
				switch order {
				case "assignment-first":
					if err1 != nil {
						t.Fatal(err1)
					}
					want := apperror.Conflict
					if kind == "held" {
						want = apperror.Forbidden
					}
					mgmtKind(t, err2, want)
				case "assignment-rollback":
					if err1 == nil || err2 != nil {
						t.Fatalf("rollback=%v action=%v", err1, err2)
					}
				case "action-first":
					if err1 != nil {
						t.Fatal(err1)
					}
					if kind == "assigned" {
						mgmtKind(t, err2, apperror.Validation)
					} else if err2 != nil {
						t.Fatal(err2)
					}
				}
			})
		}
	}
}

func TestIntegrationAdministrationBootstrapNextMeAndProtection(t *testing.T) {
	ctx, pool := newDB(t)
	repo := identitypg.New(pool)
	login := identity.NewService(repo, time.Hour)
	admin, err := login.CreateUser(ctx, "admin@example.test", accountPassword)
	if err != nil {
		t.Fatal(err)
	}
	bootstrap := rbac.NewService(New(pool))
	if err = bootstrap.SyncAndGrantAdmin(ctx, admin.Email); err != nil {
		t.Fatal(err)
	}
	// Model the deployed old catalog before the explicit upgrade bootstrap.
	exec(t, ctx, pool, `DELETE FROM permissions WHERE name IN ('users.read','users.manage','users.credentials.manage')`)
	_, raw, err := login.Login(ctx, admin.Email, accountPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	principal, err := login.Authenticate(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	authz := rbac.NewAuthorizationService(New(pool))
	auth := identityhttp.New(login, "https://admin.example.test", false, authz)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	api := router.Group("/api/v1")
	auth.Register(api)
	administrationhttp.New(identity.NewAdministrationService(repo), auth.Auth(), auth.CSRF(), authz).Register(api)
	rbachttp.NewManagementHandler(management.NewService(New(pool)), auth.Auth(), auth.CSRF(), authz).Register(api)
	call := func(method, path, body, token, csrf string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://admin.example.test")
		req.Header.Set("X-CSRF-Token", csrf)
		req.AddCookie(&http.Cookie{Name: identityhttp.CookieName, Value: token})
		router.ServeHTTP(w, req)
		return w
	}
	permissions := func(w *httptest.ResponseRecorder) []string {
		t.Helper()
		var response struct {
			Data struct {
				Permissions []string       `json:"permissions"`
				User        map[string]any `json:"user"`
			} `json:"data"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || len(response.Data.User) != 2 {
			t.Fatalf("me=%d %s", w.Code, w.Body.String())
		}
		return response.Data.Permissions
	}
	before := permissions(call("GET", "/auth/me", "", raw, ""))
	for _, p := range []string{"users.read", "users.manage", "users.credentials.manage"} {
		if slices.Contains(before, p) {
			t.Fatal("new permission available before bootstrap")
		}
	}
	if err = bootstrap.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	after := permissions(call("GET", "/auth/me", "", raw, ""))
	for _, p := range []string{"users.read", "users.manage", "users.credentials.manage"} {
		if !slices.Contains(after, p) {
			t.Fatal("next me failed to see bootstrap permission")
		}
	}
	devRole := insertRole(t, ctx, pool, "DeVeLoPeR", false)
	for _, name := range []string{"editor", "viewer", "developer", "directory-reader"} {
		t.Run(name, func(t *testing.T) {
			user, err := login.CreateUser(ctx, name+"@example.test", accountPassword)
			if err != nil {
				t.Fatal(err)
			}
			role := devRole
			if name == "editor" || name == "viewer" {
				role = mgmtRoleID(t, ctx, pool, name)
			} else if name == "directory-reader" {
				role = insertRole(t, ctx, pool, name, false)
				mapRole(t, ctx, pool, role, "users.read")
			}
			grantRole(t, ctx, pool, user.ID, role)
			_, token, err := login.Login(ctx, user.Email, accountPassword, "")
			if err != nil {
				t.Fatal(err)
			}
			p, err := login.Authenticate(ctx, token)
			if err != nil {
				t.Fatal(err)
			}
			got := permissions(call("GET", "/auth/me", "", token, ""))
			for _, permission := range []string{"users.read", "users.manage", "users.credentials.manage"} {
				want := name == "developer" || (name == "directory-reader" && permission == "users.read")
				if slices.Contains(got, permission) != want {
					t.Fatal("unexpected role permission")
				}
			}
			if name == "directory-reader" {
				if w := call("GET", "/users/"+admin.ID+"/roles", "", token, ""); w.Code != 403 {
					t.Fatal("users.read leaked role assignments")
				}
				return
			}
			if name != "developer" {
				return
			}
			if len(got) != len(rbac.Catalog()) {
				t.Fatal("developer catalog mismatch")
			}
			detail := call("GET", "/users/"+user.ID, "", raw, "")
			if detail.Code != 200 || !strings.Contains(detail.Body.String(), `"management_protected":true`) {
				t.Fatal("mixed-case developer not protected in DTO")
			}
			for _, credentials := range []struct{ token, csrf string }{{raw, principal.CSRFToken}, {token, p.CSRFToken}} {
				for _, route := range []struct{ method, path, body string }{{"PATCH", "/users/" + user.ID, `{"active":false}`}, {"PUT", "/users/" + user.ID + "/password", `{"password":"new long password 123"}`}, {"DELETE", "/users/" + user.ID + "/sessions", ""}, {"PUT", "/users/" + user.ID + "/roles", `{"roles":["` + devRole + `"]}`}, {"PUT", "/users/" + user.ID + "/roles", `{"roles":[]}`}, {"PATCH", "/roles/" + devRole, `{"description":"changed"}`}, {"PUT", "/roles/" + devRole + "/permissions", `{"permissions":[]}`}, {"DELETE", "/roles/" + devRole, ""}} {
					if w := call(route.method, route.path, route.body, credentials.token, credentials.csrf); w.Code != 403 {
						t.Fatalf("protected %s %s=%d %s", route.method, route.path, w.Code, w.Body.String())
					}
				}
			}
		})
	}
	custom := insertRole(t, ctx, pool, "support", false)
	for _, permission := range []string{"users.manage", "users.credentials.manage", "users.read"} {
		w := call("PUT", "/roles/"+custom+"/permissions", `{"permissions":["`+permission+`"]}`, raw, principal.CSRFToken)
		want := 400
		if permission == "users.read" {
			want = 200
		}
		if w.Code != want {
			t.Fatalf("custom permission=%s status=%d", permission, w.Code)
		}
	}
	if w := call("DELETE", "/users/"+admin.ID+"/sessions", "", raw, principal.CSRFToken); w.Code != 204 {
		t.Fatalf("self revoke=%d", w.Code)
	}
	if w := call("GET", "/auth/me", "", raw, ""); w.Code != 401 {
		t.Fatal("self-revoked cookie remains authenticated")
	}
}

func TestIntegrationAdministrationSessionReplacementRollbackAndOwnership(t *testing.T) {
	f := newAdministration(t)
	session, raw, err := f.login.Login(f.ctx, f.target.Email, accountPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	invalid := session
	invalid.TokenHash = [32]byte{1}
	invalid.CSRFToken = "invalid"
	if err = identitypg.New(f.pool).ReplaceSession(f.ctx, &invalid, &session.TokenHash); err == nil {
		t.Fatal("invalid insert accepted")
	}
	if _, err = f.login.Authenticate(f.ctx, raw); err != nil {
		t.Fatal("failed replacement deleted original session")
	}
	if n := count(t, f.ctx, f.pool, "sessions WHERE user_id='"+f.target.ID+"'"); n != 1 {
		t.Fatal("replacement left partial session state")
	}
	principal, _ := identity.PrincipalFromContext(f.actorCtx)
	principal.SessionHash = session.TokenHash
	wrongOwner := identity.WithPrincipal(f.ctx, principal)
	email := "denied@example.test"
	_, err = f.users.Patch(wrongOwner, f.target.ID, identity.UserPatch{Email: &email})
	mgmtKind(t, err, apperror.Unauthorized)
	after, err := f.users.Detail(f.ctx, f.target.ID)
	if err != nil || after.Email != f.target.Email {
		t.Fatal("session ownership bypass wrote target")
	}
}

func TestIntegrationAdministrationDeveloperIsNotAnAdminSubstitute(t *testing.T) {
	f := newAdministration(t)
	developer := insertRole(t, f.ctx, f.pool, "DeVeLoPeR", false)
	grantRole(t, f.ctx, f.pool, f.target.ID, developer)
	devCtx := mgmtPrincipal(t, f.ctx, f.pool, f.target.ID)
	inactive := false
	_, err := f.users.Patch(devCtx, f.actor.ID, identity.UserPatch{Active: &inactive})
	mgmtKind(t, err, apperror.Conflict)
	_, err = management.NewService(New(f.pool)).ReplaceUserRoles(devCtx, f.target.ID, f.actor.ID, []string{})
	mgmtKind(t, err, apperror.Conflict)
	after, err := f.users.Detail(f.ctx, f.actor.ID)
	if err != nil || !after.Active {
		t.Fatal("developer substituted for system admin")
	}
}
func TestIntegrationAdministrationGenerationOverflowRollsBack(t *testing.T) {
	f := newAdministration(t)
	_, raw, err := f.login.Login(f.ctx, f.target.Email, accountPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	exec(t, f.ctx, f.pool, `UPDATE users SET auth_generation=9223372036854775807 WHERE id=$1::uuid`, f.target.ID)
	before, err := f.users.Detail(f.ctx, f.target.ID)
	if err != nil {
		t.Fatal(err)
	}
	err = f.users.Revoke(f.actorCtx, f.target.ID)
	mgmtKind(t, err, apperror.Internal)
	after, err := f.users.Detail(f.ctx, f.target.ID)
	if err != nil || after != before {
		t.Fatal("overflow partially changed public state")
	}
	if _, err = f.login.Authenticate(f.ctx, raw); err != nil {
		t.Fatal("overflow partially revoked sessions")
	}
}
