package taxonomyhttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/modules/taxonomy"
	"golang-core/backend/internal/platform/httpapi"
)

const (
	linkContentID = "00000000-0000-4000-8000-000000000100"
	// linkLetterID has hex letters, so its upper-case form differs from it.
	linkLetterID = "abcdefab-cdef-4abc-8def-abcdefabcdef"
)

// linkMemoryRepo is an in-memory taxonomy.Repository for the content-link
// methods. The embedded nil interface makes any other call panic. It follows
// the contract: the content is checked first, an unknown reference fails the
// whole replace and leaves the links unchanged.
type linkMemoryRepo struct {
	taxonomy.Repository
	live     map[string]bool
	cats     map[string]taxonomy.Category
	tags     map[string]taxonomy.Tag
	catLinks map[string][]string
	tagLinks map[string][]string
	err      error
	reads    int
	replaces int
}

func newLinkMemoryRepo() *linkMemoryRepo {
	r := &linkMemoryRepo{
		live:     map[string]bool{linkContentID: true},
		cats:     map[string]taxonomy.Category{},
		tags:     map[string]taxonomy.Tag{},
		catLinks: map[string][]string{},
		tagLinks: map[string][]string{},
	}
	for n, name := range map[int]string{1: "Zeta", 2: "Alpha", 3: "Alpha"} {
		r.cats[idN(n)] = taxonomy.Category{ID: idN(n), Name: name, Slug: "c" + idN(n)[35:], CreatedAt: created0, UpdatedAt: created0}
		r.tags[idN(n)] = taxonomy.Tag{ID: idN(n), Name: name, Slug: "t" + idN(n)[35:], CreatedAt: created0, UpdatedAt: created0}
	}
	r.cats[idN(3)] = taxonomy.Category{ID: idN(3), Name: "Alpha", Slug: "c3", ParentID: ptr(idN(1)), CreatedAt: created0, UpdatedAt: created0}
	r.cats[linkLetterID] = taxonomy.Category{ID: linkLetterID, Name: "Beta", Slug: "beta", CreatedAt: created0, UpdatedAt: created0}
	r.tags[linkLetterID] = taxonomy.Tag{ID: linkLetterID, Name: "Beta", Slug: "beta", CreatedAt: created0, UpdatedAt: created0}
	return r
}

func (r *linkMemoryRepo) catsOf(content string) []taxonomy.Category {
	out := []taxonomy.Category{}
	for _, id := range r.catLinks[content] {
		out = append(out, r.cats[id])
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (r *linkMemoryRepo) tagsOf(content string) []taxonomy.Tag {
	out := []taxonomy.Tag{}
	for _, id := range r.tagLinks[content] {
		out = append(out, r.tags[id])
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (r *linkMemoryRepo) CategoriesOfContent(_ context.Context, id string) ([]taxonomy.Category, error) {
	r.reads++
	if r.err != nil {
		return nil, r.err
	}
	if !r.live[id] {
		return nil, taxonomy.ErrContentNotFound
	}
	return r.catsOf(id), nil
}

func (r *linkMemoryRepo) TagsOfContent(_ context.Context, id string) ([]taxonomy.Tag, error) {
	r.reads++
	if r.err != nil {
		return nil, r.err
	}
	if !r.live[id] {
		return nil, taxonomy.ErrContentNotFound
	}
	return r.tagsOf(id), nil
}

func (r *linkMemoryRepo) ReplaceContentCategories(_ context.Context, content string, ids []string) ([]taxonomy.Category, error) {
	r.replaces++
	if r.err != nil {
		return nil, r.err
	}
	if !r.live[content] {
		return nil, taxonomy.ErrContentNotFound
	}
	for _, id := range ids {
		if _, ok := r.cats[id]; !ok {
			return nil, taxonomy.ErrCategoryRefNotFound
		}
	}
	r.catLinks[content] = append([]string{}, ids...)
	return r.catsOf(content), nil
}

func (r *linkMemoryRepo) ReplaceContentTags(_ context.Context, content string, ids []string) ([]taxonomy.Tag, error) {
	r.replaces++
	if r.err != nil {
		return nil, r.err
	}
	if !r.live[content] {
		return nil, taxonomy.ErrContentNotFound
	}
	for _, id := range ids {
		if _, ok := r.tags[id]; !ok {
			return nil, taxonomy.ErrTagRefNotFound
		}
	}
	r.tagLinks[content] = append([]string{}, ids...)
	return r.tagsOf(content), nil
}

func linkRouter(repo *linkMemoryRepo) *gin.Engine {
	return linkRouterWith(repo, grant(rbac.ContentRead, rbac.ContentUpdate))
}

func linkRouterWith(repo *linkMemoryRepo, authz rbachttp.Authorizer) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	NewContentLinkHandler(taxonomy.NewContentLinkService(repo), fakeAuth, fakeCSRF, authz).Register(router.Group("/api/v1"))
	return router
}

func linkPath(id, kind string) string { return "/api/v1/contents/" + id + "/" + kind }

func linkPut(router *gin.Engine, id, kind, body string) reply {
	return do(router, "PUT", linkPath(id, kind), body, writeHeaders)
}

func linkGet(router *gin.Engine, id, kind string) reply {
	return do(router, "GET", linkPath(id, kind), "", readHeaders)
}

// linkData decodes {"data":[...]} and returns the ids in order. It fails on a
// data value that is not an array, so null is rejected.
func linkData(t *testing.T, r reply) []string {
	t.Helper()
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	r.decode(t, &body)
	if body.Data == nil {
		t.Fatalf("data is not an array: %s", r.raw)
	}
	ids := []string{}
	for _, item := range body.Data {
		ids = append(ids, item.ID)
	}
	return ids
}

func requireLinks(t *testing.T, repo *linkMemoryRepo, cats, tags []string) {
	t.Helper()
	gotCats, gotTags := repo.catLinks[linkContentID], repo.tagLinks[linkContentID]
	if len(gotCats) == 0 {
		gotCats = nil
	}
	if len(gotTags) == 0 {
		gotTags = nil
	}
	if !reflect.DeepEqual(gotCats, cats) || !reflect.DeepEqual(gotTags, tags) {
		t.Fatalf("links categories=%v tags=%v, want %v and %v", gotCats, gotTags, cats, tags)
	}
}

var linkKinds = []string{"categories", "tags"}

func TestContentLinkReplaceReadAndClear(t *testing.T) {
	for _, kind := range linkKinds {
		t.Run(kind, func(t *testing.T) {
			repo := newLinkMemoryRepo()
			router := linkRouter(repo)
			key := kind

			// An empty set reads as [] and not null.
			got := linkGet(router, linkContentID, kind)
			if got.status != 200 || got.raw != `{"data":[]}` {
				t.Fatalf("empty read: %d %s", got.status, got.raw)
			}
			got.requireNoStore(t)

			// Sorted by name then id; uppercase ids are accepted.
			body := `{"` + key + `":["` + idN(1) + `","` + strings.ToUpper(linkLetterID) + `","` + idN(3) + `","` + idN(2) + `"]}`
			put := linkPut(router, linkContentID, kind, body)
			if put.status != 200 {
				t.Fatalf("put: %d %s", put.status, put.raw)
			}
			put.requireNoStore(t)
			want := []string{idN(2), idN(3), linkLetterID, idN(1)}
			if got := linkData(t, put); !reflect.DeepEqual(got, want) {
				t.Fatalf("put ids=%v want %v", got, want)
			}
			if again := linkGet(router, linkContentID, kind); again.status != 200 || !reflect.DeepEqual(linkData(t, again), want) {
				t.Fatalf("get after put: %d %s", again.status, again.raw)
			}

			// A second PUT replaces the whole set: adds the missing, drops the rest.
			put = linkPut(router, linkContentID, kind, `{"`+key+`":["`+idN(1)+`"]}`)
			if put.status != 200 || !reflect.DeepEqual(linkData(t, put), []string{idN(1)}) {
				t.Fatalf("second put: %d %s", put.status, put.raw)
			}
			if again := linkGet(router, linkContentID, kind); !reflect.DeepEqual(linkData(t, again), []string{idN(1)}) {
				t.Fatalf("get after second put: %s", again.raw)
			}

			// [] clears every link and answers a real empty array.
			put = linkPut(router, linkContentID, kind, `{"`+key+`":[]}`)
			if put.status != 200 || put.raw != `{"data":[]}` {
				t.Fatalf("clear: %d %s", put.status, put.raw)
			}
			if again := linkGet(router, linkContentID, kind); again.raw != `{"data":[]}` {
				t.Fatalf("get after clear: %s", again.raw)
			}
		})
	}
}

func TestContentLinkObjectShape(t *testing.T) {
	repo := newLinkMemoryRepo()
	router := linkRouter(repo)
	cats := linkPut(router, linkContentID, "categories", `{"categories":["`+idN(3)+`"]}`)
	var c struct {
		Data []map[string]any `json:"data"`
	}
	cats.decode(t, &c)
	if len(c.Data) != 1 || len(c.Data[0]) != 7 {
		t.Fatalf("category object: %s", cats.raw)
	}
	for _, key := range []string{"id", "name", "slug", "parent_id", "sort_order", "created_at", "updated_at"} {
		if _, ok := c.Data[0][key]; !ok {
			t.Fatalf("category object lacks %s: %s", key, cats.raw)
		}
	}
	if c.Data[0]["parent_id"] != idN(1) || c.Data[0]["created_at"] != "2026-11-14T12:47:51Z" {
		t.Fatalf("category object: %s", cats.raw)
	}
	tags := linkPut(router, linkContentID, "tags", `{"tags":["`+idN(1)+`"]}`)
	var tg struct {
		Data []map[string]any `json:"data"`
	}
	tags.decode(t, &tg)
	if len(tg.Data) != 1 || len(tg.Data[0]) != 5 {
		t.Fatalf("tag object: %s", tags.raw)
	}
	if _, ok := tg.Data[0]["parent_id"]; ok {
		t.Fatalf("tag object has parent_id: %s", tags.raw)
	}
}

func TestContentLinkIgnoresOtherKeys(t *testing.T) {
	repo := newLinkMemoryRepo()
	router := linkRouter(repo)
	// Unknown keys, the other list and an id are ignored.
	put := linkPut(router, linkContentID, "categories", `{"categories":["`+idN(1)+`"],"tags":"junk","id":5,"extra":{}}`)
	if put.status != 200 {
		t.Fatalf("put: %d %s", put.status, put.raw)
	}
	requireLinks(t, repo, []string{idN(1)}, nil)
}

func TestContentLinkBodyErrors(t *testing.T) {
	for _, kind := range linkKinds {
		other := "tags"
		if kind == "tags" {
			other = "categories"
		}
		dupUpper := strings.ToUpper(linkLetterID)
		for _, tc := range []struct {
			name string
			body string
			code string
		}{
			{"empty object", `{}`, "required"},
			{"other list only", `{"` + other + `":[]}`, "required"},
			{"null", `{"` + kind + `":null}`, "required"},
			{"string", `{"` + kind + `":"` + idN(1) + `"}`, "type"},
			{"number", `{"` + kind + `":5}`, "type"},
			{"bool", `{"` + kind + `":true}`, "type"},
			{"object", `{"` + kind + `":{"a":"` + idN(1) + `"}}`, "type"},
			{"number element", `{"` + kind + `":["` + idN(1) + `",7]}`, "type"},
			{"null element", `{"` + kind + `":[null]}`, "type"},
			{"object element", `{"` + kind + `":[{}]}`, "type"},
			{"array element", `{"` + kind + `":[["` + idN(1) + `"]]}`, "type"},
			{"bool element", `{"` + kind + `":[false]}`, "type"},
			{"malformed uuid", `{"` + kind + `":["` + idN(1) + `","nope"]}`, "uuid"},
			{"empty string element", `{"` + kind + `":[""]}`, "uuid"},
			{"uuid without dashes", `{"` + kind + `":["00000000000040008000000000000001"]}`, "uuid"},
			{"duplicate", `{"` + kind + `":["` + idN(1) + `","` + idN(1) + `"]}`, "unique"},
			{"duplicate differing in case", `{"` + kind + `":["` + linkLetterID + `","` + dupUpper + `"]}`, "unique"},
			{"uuid wins over unique", `{"` + kind + `":["` + idN(1) + `","` + idN(1) + `","nope"]}`, "uuid"},
		} {
			t.Run(kind+" "+tc.name, func(t *testing.T) {
				repo := newLinkMemoryRepo()
				repo.catLinks[linkContentID] = []string{idN(2)}
				repo.tagLinks[linkContentID] = []string{idN(2)}
				router := linkRouter(repo)
				got := linkPut(router, linkContentID, kind, tc.body)
				got.requireError(t, 400, "VALIDATION_ERROR", fieldErr(kind, tc.code))
				// Neither the rejected value nor the id reaches the response.
				for _, leak := range []string{"nope", "\"7\"", idN(1), dupUpper} {
					if strings.Contains(got.raw, leak) {
						t.Fatalf("response echoes %q: %s", leak, got.raw)
					}
				}
				if repo.replaces != 0 {
					t.Fatal("invalid body reached the repository")
				}
				requireLinks(t, repo, []string{idN(2)}, []string{idN(2)})
			})
		}
	}
}

func TestContentLinkMalformedAndOversizedBodies(t *testing.T) {
	huge := `{"categories":[` + strings.Repeat(`"`+idN(1)+`",`, 30000) + `"` + idN(1) + `"]}`
	if len(huge) <= maxBodyBytes {
		t.Fatalf("test body is only %d bytes", len(huge))
	}
	trailingSpace := `{"categories":[]}` + strings.Repeat(" ", maxBodyBytes)
	for _, tc := range []struct{ name, body string }{
		{"empty body", ``},
		{"truncated", `{"categories":[`},
		{"not JSON", `categories`},
		{"null root", `null`},
		{"array root", `[]`},
		{"string root", `"x"`},
		{"two values", `{"categories":[]} {"categories":[]}`},
		{"over 1 MiB", huge},
		{"valid JSON then 1 MiB of space", trailingSpace},
	} {
		for _, kind := range linkKinds {
			t.Run(kind+" "+tc.name, func(t *testing.T) {
				repo := newLinkMemoryRepo()
				repo.catLinks[linkContentID] = []string{idN(2)}
				body := tc.body
				if kind == "tags" {
					body = strings.Replace(body, "categories", "tags", 1)
				}
				got := linkPut(linkRouter(repo), linkContentID, kind, body)
				got.requireError(t, 400, "VALIDATION_ERROR")
				if repo.replaces != 0 {
					t.Fatal("invalid body reached the repository")
				}
				requireLinks(t, repo, []string{idN(2)}, nil)
			})
		}
	}
	// A body just under the limit is read.
	repo := newLinkMemoryRepo()
	pad := strings.Repeat(" ", maxBodyBytes-len(`{"categories":[]}`))
	if got := linkPut(linkRouter(repo), linkContentID, "categories", `{"categories":[]}`+pad); got.status != 200 {
		t.Fatalf("body of exactly 1 MiB: %d %s", got.status, got.raw)
	}
}

func TestContentLinkIDValidation(t *testing.T) {
	for _, kind := range linkKinds {
		for _, id := range []string{"not-a-uuid", "0000", "00000000-0000-4000-8000-00000000010g"} {
			t.Run(kind+" "+id, func(t *testing.T) {
				repo := newLinkMemoryRepo()
				router := linkRouter(repo)
				linkGet(router, id, kind).requireError(t, 400, "VALIDATION_ERROR", fieldErr("id", "uuid"))
				// The id is checked before the body is read, so a bad body adds nothing.
				for _, body := range []string{`{"` + kind + `":[]}`, `{`, `{}`, `{"` + kind + `":["nope"]}`} {
					linkPut(router, id, kind, body).requireError(t, 400, "VALIDATION_ERROR", fieldErr("id", "uuid"))
				}
				if repo.reads != 0 || repo.replaces != 0 {
					t.Fatal("malformed id reached the repository")
				}
			})
		}
	}
}

func TestContentLinkMissingContentIs404BeforeExists(t *testing.T) {
	for _, kind := range linkKinds {
		t.Run(kind, func(t *testing.T) {
			repo := newLinkMemoryRepo()
			repo.live[idN(100)] = false // soft-deleted
			router := linkRouter(repo)
			for _, id := range []string{unknownID, idN(100), strings.ToUpper(unknownID)} {
				linkGet(router, id, kind).requireError(t, 404, "NOT_FOUND")
				linkPut(router, id, kind, `{"`+kind+`":[]}`).requireError(t, 404, "NOT_FOUND")
				linkPut(router, id, kind, `{"`+kind+`":["`+idN(1)+`"]}`).requireError(t, 404, "NOT_FOUND")
				// An unknown reference does not turn the 404 into a 400.
				linkPut(router, id, kind, `{"`+kind+`":["`+unknownID+`"]}`).requireError(t, 404, "NOT_FOUND")
			}
		})
	}
}

func TestContentLinkUnknownReferenceIs400AndAtomic(t *testing.T) {
	for _, kind := range linkKinds {
		t.Run(kind, func(t *testing.T) {
			repo := newLinkMemoryRepo()
			repo.catLinks[linkContentID] = []string{idN(2)}
			repo.tagLinks[linkContentID] = []string{idN(2)}
			router := linkRouter(repo)
			body := `{"` + kind + `":["` + idN(1) + `","` + unknownID + `","` + idN(3) + `"]}`
			got := linkPut(router, linkContentID, kind, body)
			got.requireError(t, 400, "VALIDATION_ERROR", fieldErr(kind, "exists"))
			if strings.Contains(got.raw, unknownID) {
				t.Fatalf("response echoes the id: %s", got.raw)
			}
			requireLinks(t, repo, []string{idN(2)}, []string{idN(2)})
		})
	}
}

func TestContentLinkRoutesRequireSession(t *testing.T) {
	repo := newLinkMemoryRepo()
	authz := grant(rbac.ContentRead, rbac.ContentUpdate)
	router := linkRouterWith(repo, authz)
	for _, kind := range linkKinds {
		path := linkPath(linkContentID, kind)
		// Without a session even a valid CSRF pair gets 401, not 403.
		headers := map[string]string{"X-CSRF-Token": csrfToken, "Origin": testOrigin}
		do(router, "GET", path, "", headers).requireError(t, 401, "UNAUTHORIZED")
		do(router, "PUT", path, `{"`+kind+`":[]}`, headers).requireError(t, 401, "UNAUTHORIZED")
	}
	if repo.reads != 0 || repo.replaces != 0 || len(authz.asked) != 0 {
		t.Fatalf("unauthenticated request got further: reads=%d replaces=%d asked=%v", repo.reads, repo.replaces, authz.asked)
	}
}

func TestContentLinkWritesRequireCSRFAndOrigin(t *testing.T) {
	for name, drop := range map[string]func(map[string]string){
		"missing token": func(h map[string]string) { delete(h, "X-CSRF-Token") },
		"wrong token":   func(h map[string]string) { h["X-CSRF-Token"] = "other" },
		"wrong origin":  func(h map[string]string) { h["Origin"] = "http://evil.test" },
		"no origin":     func(h map[string]string) { delete(h, "Origin") },
	} {
		for _, kind := range linkKinds {
			t.Run(name+" "+kind, func(t *testing.T) {
				repo, authz := newLinkMemoryRepo(), grant(rbac.ContentRead, rbac.ContentUpdate)
				headers := map[string]string{}
				for k, v := range writeHeaders {
					headers[k] = v
				}
				drop(headers)
				got := do(linkRouterWith(repo, authz), "PUT", linkPath(linkContentID, kind), `{"`+kind+`":["`+idN(1)+`"]}`, headers)
				got.requireError(t, 403, "FORBIDDEN")
				if repo.replaces != 0 || len(authz.asked) != 0 {
					t.Fatalf("replaces=%d asked=%v", repo.replaces, authz.asked)
				}
			})
		}
	}
	// GET stays CSRF-free.
	if got := linkGet(linkRouter(newLinkMemoryRepo()), linkContentID, "tags"); got.status != 200 {
		t.Fatalf("GET without CSRF: %d", got.status)
	}
}

func TestContentLinkRoutesAskTheirPermission(t *testing.T) {
	for _, kind := range linkKinds {
		for _, method := range []string{"GET", "PUT"} {
			t.Run(kind+" "+method, func(t *testing.T) {
				perm, other := rbac.ContentRead, rbac.ContentUpdate
				headers, body := readHeaders, ""
				if method == "PUT" {
					perm, other = rbac.ContentUpdate, rbac.ContentRead
					headers, body = writeHeaders, `{"`+kind+`":["`+idN(1)+`"]}`
				}
				// Every permission but the required one is not enough, the
				// taxonomy permissions included.
				denied := newLinkMemoryRepo()
				authz := grant(other, rbac.CategoriesRead, rbac.CategoriesCreate, rbac.CategoriesUpdate, rbac.CategoriesDelete, rbac.CategoriesReorder, rbac.TagsRead, rbac.TagsCreate, rbac.TagsUpdate, rbac.TagsDelete, rbac.ContentCreate, rbac.ContentDelete)
				do(linkRouterWith(denied, authz), method, linkPath(linkContentID, kind), body, headers).requireError(t, 403, "FORBIDDEN")
				if !reflect.DeepEqual(authz.asked, []rbac.Permission{perm}) || denied.replaces != 0 {
					t.Fatalf("asked=%v replaces=%d, want only %s", authz.asked, denied.replaces, perm)
				}
				// The required permission alone is enough.
				got := do(linkRouterWith(newLinkMemoryRepo(), grant(perm)), method, linkPath(linkContentID, kind), body, headers)
				if got.status != 200 {
					t.Fatalf("status=%d %s", got.status, got.raw)
				}
				got.requireNoStore(t)
			})
		}
	}
}

// Without the permission the answer is 403 even for a malformed or unknown id
// and an invalid body: authorization runs before validation.
func TestContentLinkUnauthorisedUserGets403BeforeValidation(t *testing.T) {
	for _, kind := range linkKinds {
		for _, id := range []string{linkContentID, "not-a-uuid", unknownID} {
			t.Run(kind+" "+id, func(t *testing.T) {
				repo := newLinkMemoryRepo()
				router := linkRouterWith(repo, grant())
				linkGet(router, id, kind).requireError(t, 403, "FORBIDDEN")
				linkPut(router, id, kind, `{`).requireError(t, 403, "FORBIDDEN")
				linkPut(router, id, kind, `{"`+kind+`":["`+idN(1)+`"]}`).requireError(t, 403, "FORBIDDEN")
				if repo.reads != 0 || repo.replaces != 0 {
					t.Fatal("forbidden request reached the repository")
				}
			})
		}
	}
}

func TestContentLinkAuthorizerFailureIs500WithoutDetail(t *testing.T) {
	for _, kind := range linkKinds {
		for _, method := range []string{"GET", "PUT"} {
			t.Run(kind+" "+method, func(t *testing.T) {
				repo := newLinkMemoryRepo()
				authz := grant(rbac.ContentRead, rbac.ContentUpdate)
				authz.err = errors.New("pq: password authentication failed for user secret-user")
				headers, body := readHeaders, ""
				if method == "PUT" {
					headers, body = writeHeaders, `{"`+kind+`":[]}`
				}
				got := do(linkRouterWith(repo, authz), method, linkPath(linkContentID, kind), body, headers)
				got.requireError(t, 500, "INTERNAL_ERROR")
				if strings.Contains(got.raw, "secret-user") {
					t.Fatalf("detail leaked: %s", got.raw)
				}
				if repo.reads != 0 || repo.replaces != 0 {
					t.Fatal("failed authorization reached the repository")
				}
			})
		}
	}
}

func TestContentLinkRepositoryFailureIs500WithoutDetail(t *testing.T) {
	for _, kind := range linkKinds {
		for _, method := range []string{"GET", "PUT"} {
			t.Run(kind+" "+method, func(t *testing.T) {
				repo := newLinkMemoryRepo()
				repo.err = errors.New("connection to 10.0.0.1 refused")
				headers, body := readHeaders, ""
				if method == "PUT" {
					headers, body = writeHeaders, `{"`+kind+`":[]}`
				}
				got := do(linkRouter(repo), method, linkPath(linkContentID, kind), body, headers)
				got.requireError(t, 500, "INTERNAL_ERROR")
				if strings.Contains(got.raw, "10.0.0.1") {
					t.Fatalf("detail leaked: %s", got.raw)
				}
			})
		}
	}
}

// Every status of the four routes carries no-store and the error envelope has
// a request_id (requireError checks both); successes are checked here.
func TestContentLinkSuccessIsNoStoreEnvelope(t *testing.T) {
	router := linkRouter(newLinkMemoryRepo())
	for _, kind := range linkKinds {
		for _, got := range []reply{
			linkGet(router, linkContentID, kind),
			linkPut(router, linkContentID, kind, `{"`+kind+`":["`+idN(1)+`"]}`),
		} {
			got.requireNoStore(t)
			var envelope map[string]json.RawMessage
			got.decode(t, &envelope)
			if got.status != 200 || len(envelope) != 1 || envelope["data"] == nil {
				t.Fatalf("not a data envelope: %d %s", got.status, got.raw)
			}
		}
	}
}
