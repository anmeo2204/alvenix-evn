package postgres

import (
	"errors"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"os"
	"strings"
	"testing"

	"golang-core/backend/internal/modules/rbac"

	"github.com/jackc/pgx/v5/pgconn"
)

// newSchemaPool enforces local golang_core_test (including fallback hosts),
// creates a random schema, scopes search_path and drops only that schema.
// This test applies only Up sections and never executes a rollback migration.
func TestIntegrationMediaSchema(t *testing.T) {
	ctx, pool := newSchemaPool(t)
	up := func(name string) {
		t.Helper()
		raw, err := os.ReadFile("../../../../migrations/" + name + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		sql, _, _ := strings.Cut(string(raw), "-- +goose Down")
		exec(t, ctx, pool, strings.TrimPrefix(sql, "-- +goose Up"))
	}
	for _, name := range []string{"20261109000100_identity", "20261114000100_content", "20261117000100_content_soft_delete", "20261117100100_rbac", "20261118000100_taxonomy", "20261119000100_content_lifecycle"} {
		up(name)
	}
	content := queryString(t, ctx, pool, `INSERT INTO contents(title,slug,body) VALUES ('Existing','existing','preserved') RETURNING id::text`)
	exec(t, ctx, pool, `INSERT INTO categories(name,slug) VALUES ('Existing category','existing'); INSERT INTO tags(name,slug) VALUES ('Existing tag','existing'); INSERT INTO content_categories SELECT contents.id,categories.id FROM contents,categories; INSERT INTO content_tags SELECT contents.id,tags.id FROM contents,tags`)
	user := insertUser(t, ctx, pool, "existing@example.com", true)
	role := insertRole(t, ctx, pool, "existing", false)
	insertPermission(t, ctx, pool, "content.read")
	grantRole(t, ctx, pool, user, role)
	mapRole(t, ctx, pool, role, "content.read")
	// Compare complete row values across every preexisting business table.
	tables := []string{"contents", "users", "sessions", "roles", "permissions", "user_roles", "role_permissions", "categories", "tags", "content_categories", "content_tags"}
	before := map[string]string{}
	snapshot := func(table string) string {
		return queryString(t, ctx, pool, `SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text FROM `+table+` r`)
	}
	for _, table := range tables {
		before[table] = snapshot(table)
	}
	up("20261120000100_media")
	for _, table := range tables {
		if got := snapshot(table); got != before[table] {
			t.Fatalf("%s changed: %s -> %s", table, before[table], got)
		}
	}
	for _, table := range []string{"media_folders", "media", "media_variants", "media_jobs", "content_media"} {
		if got := queryString(t, ctx, pool, `SELECT to_regclass($1)::text`, table); got != table {
			t.Fatalf("missing table %s", table)
		}
	}
	for _, index := range []string{"media_folders_parent_id_idx", "media_live_lookup_idx", "media_variants_media_key", "media_jobs_active_key", "media_jobs_due_idx", "media_jobs_media_id_idx", "content_media_featured_key", "content_media_media_id_idx", "content_media_pair_role_key"} {
		if queryString(t, ctx, pool, `SELECT to_regclass($1)::text`, index) != index {
			t.Fatalf("missing index %s", index)
		}
	}
	folder := queryString(t, ctx, pool, `INSERT INTO media_folders(name) VALUES ('Folder') RETURNING id::text`)
	media := queryString(t, ctx, pool, `INSERT INTO media(storage_backend,original_key,name,verified_mime,bytes,checksum,kind,folder_id) VALUES ('local','original/photo.jpg','Photo','image/jpeg',12,'digest','image',$1) RETURNING id::text`, folder)
	if got := queryString(t, ctx, pool, `SELECT visibility || ':' || status || ':' || original_key FROM media WHERE id=$1`, media); got != "private:uploading:original/photo.jpg" || media == "original/photo.jpg" || len(media) != 36 {
		t.Fatalf("defaults/identity: %s %s", media, got)
	}
	second := queryString(t, ctx, pool, `INSERT INTO media(storage_backend,original_key,name,verified_mime,bytes,checksum,kind) VALUES ('local','other','Other','application/pdf',0,'digest','pdf') RETURNING id::text`)
	fail := func(code, sql string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, sql, args...)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != code {
			t.Fatalf("SQLSTATE want %s got %v for %s", code, err, sql)
		}
	}
	for _, tc := range []struct{ column, value string }{{"kind", "'video'"}, {"status", "'deleted'"}, {"visibility", "'internal'"}, {"bytes", "-1"}, {"name", "' '"}, {"original_key", "''"}, {"storage_backend", "''"}, {"checksum", "''"}, {"verified_mime", "''"}} {
		t.Run(tc.column, func(t *testing.T) { fail("23514", `UPDATE media SET `+tc.column+`=`+tc.value+` WHERE id=$1`, media) })
	}
	fail("23505", `UPDATE media SET original_key='original/photo.jpg' WHERE id=$1`, second)
	fail("23503", `UPDATE media SET folder_id='00000000-0000-4000-8000-000000000000' WHERE id=$1`, media)
	fail("23514", `UPDATE media_folders SET parent_id=id WHERE id=$1`, folder)
	fail("23503", `UPDATE media_folders SET parent_id='00000000-0000-4000-8000-000000000000' WHERE id=$1`, folder)
	exec(t, ctx, pool, `INSERT INTO media_variants(media_id,variant_key,storage_backend,storage_key,verified_mime,bytes,checksum) VALUES ($1,'thumb','local','thumb','image/jpeg',1,'digest')`, media)
	fail("23505", `INSERT INTO media_variants(media_id,variant_key,storage_backend,storage_key,verified_mime,bytes,checksum) VALUES ($1,'thumb','local','another','image/jpeg',1,'digest')`, media)
	fail("23503", `UPDATE media_variants SET media_id='00000000-0000-4000-8000-000000000000'`)
	exec(t, ctx, pool, `INSERT INTO content_media(content_id,media_id,role) VALUES ($1,$2,'featured')`, content, media)
	fail("23505", `INSERT INTO content_media(content_id,media_id,role) VALUES ($1,$2,'featured')`, content, second)
	fail("23505", `INSERT INTO content_media(content_id,media_id,role) VALUES ($1,$2,'featured')`, content, media)
	fail("23514", `UPDATE content_media SET role='invalid'`)
	fail("23514", `UPDATE content_media SET position=-1`)
	fail("23503", `UPDATE content_media SET content_id='00000000-0000-4000-8000-000000000000'`)
	fail("23503", `UPDATE content_media SET media_id='00000000-0000-4000-8000-000000000000'`)
	for _, valid := range []string{"gallery", "attachment", "embedded"} {
		exec(t, ctx, pool, `INSERT INTO content_media(content_id,media_id,role) VALUES ($1,$2,$3)`, content, media, valid)
	}
	exec(t, ctx, pool, `INSERT INTO media_jobs(media_id,job_type) VALUES ($1,'thumbnail')`, media)
	fail("23505", `INSERT INTO media_jobs(media_id,job_type,status) VALUES ($1,'thumbnail','running')`, media)
	for _, tc := range []struct{ column, value string }{{"status", "'invalid'"}, {"attempts", "-1"}, {"job_type", "''"}, {"job_type", "repeat('x',101)"}, {"safe_error_code", "repeat('x',65)"}, {"safe_error_message", "repeat('x',501)"}} {
		fail("23514", `UPDATE media_jobs SET `+tc.column+`=`+tc.value)
	}
	fail("23503", `UPDATE media_jobs SET media_id='00000000-0000-4000-8000-000000000000'`)
	exec(t, ctx, pool, `UPDATE media_jobs SET status='succeeded'`)
	exec(t, ctx, pool, `INSERT INTO media_jobs(media_id,job_type) VALUES ($1,'thumbnail')`, media)
	fail("23505", `UPDATE media_jobs SET status='running' WHERE status='succeeded'`)
	exec(t, ctx, pool, `UPDATE media_jobs SET status='failed' WHERE status='succeeded'`)
	fail("23001", `DELETE FROM media WHERE id=$1`, media)
	fail("23001", `DELETE FROM media_folders WHERE id=$1`, folder)
	fail("23001", `DELETE FROM contents WHERE id=$1`, content)

	t.Run("bootstrap Media matrix", func(t *testing.T) {
		if _, err := rbactest.Sync(ctx, pool); err != nil {
			t.Fatal(err)
		}
		svc := newAuthz(pool)
		insertPermission(t, ctx, pool, "media.unknown")
		perms := []rbac.Permission{rbac.MediaRead, rbac.MediaCreate, rbac.MediaUpdate, rbac.MediaDelete, rbac.MediaRestore, rbac.MediaPublish, rbac.MediaFoldersList, rbac.MediaFoldersCreate, rbac.MediaFoldersUpdate, rbac.MediaFoldersDelete}
		for _, name := range []string{"admin", "editor", "viewer", "developer"} {
			id := insertUser(t, ctx, pool, name+"@example.com", true)
			var roleID string
			if name == "developer" {
				roleID = insertRole(t, ctx, pool, "Developer", false)
			} else {
				roleID = queryString(t, ctx, pool, `SELECT id::text FROM roles WHERE name=$1`, name)
			}
			grantRole(t, ctx, pool, id, roleID)
			for i, p := range perms {
				requireHas(t, ctx, svc, id, p, name == "admin" || name == "developer" || name == "editor" && i < 3 || name == "viewer" && i == 0)
			}
			mapRole(t, ctx, pool, roleID, "media.unknown")
			requireHas(t, ctx, svc, id, "media.unknown", false)
		}
	})
}
