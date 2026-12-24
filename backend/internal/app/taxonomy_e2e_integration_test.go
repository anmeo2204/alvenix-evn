package app

import (
	"fmt"
	"golang-core/backend/internal/modules/rbac/rbactest"
	"net/http"
	"slices"
	"strings"
	"testing"

	"golang-core/backend/internal/modules/rbac"
)

// This file is the P07 acceptance test: journeys 1 to 7 of the taxonomy
// module through the real router, real Auth/CSRF, the real AuthorizationService
// and PostgreSQL. Journey 8 (concurrent reparent) is in
// TestIntegrationTaxonomyConcurrentReparent. Users are created by the identity
// service, the catalog and system roles by the rbac bootstrap service, and
// every other role by the management API.

// e2eRoute is one taxonomy route with a body that would change data if it was
// allowed, and the permission that guards it.
type e2eRoute struct {
	name         string
	method, path string
	body         any
	perm         rbac.Permission
}

func (r e2eRoute) write() bool { return r.method != http.MethodGet }

// e2eTaxonomyRoutes lists the fifteen taxonomy routes (six for categories,
// five for tags, four for the links of a content) for the given ids.
func e2eTaxonomyRoutes(categoryID, tagID, contentID string) []e2eRoute {
	return []e2eRoute{
		{"GET /categories", http.MethodGet, "/categories", nil, rbac.CategoriesList},
		{"GET /categories/tree", http.MethodGet, "/categories/tree", nil, rbac.CategoriesList},
		{"GET /categories/:id", http.MethodGet, "/categories/" + categoryID, nil, rbac.CategoriesRead},
		{"POST /categories", http.MethodPost, "/categories", map[string]any{"name": "Denied", "slug": "denied-category"}, rbac.CategoriesCreate},
		{"PATCH /categories/:id", http.MethodPatch, "/categories/" + categoryID, map[string]any{"name": "Renamed", "parent_id": nil}, rbac.CategoriesUpdate},
		{"DELETE /categories/:id", http.MethodDelete, "/categories/" + categoryID, nil, rbac.CategoriesDelete},
		{"GET /tags", http.MethodGet, "/tags", nil, rbac.TagsList},
		{"GET /tags/:id", http.MethodGet, "/tags/" + tagID, nil, rbac.TagsRead},
		{"POST /tags", http.MethodPost, "/tags", map[string]any{"name": "Denied", "slug": "denied-tag"}, rbac.TagsCreate},
		{"PATCH /tags/:id", http.MethodPatch, "/tags/" + tagID, map[string]any{"name": "Renamed"}, rbac.TagsUpdate},
		{"DELETE /tags/:id", http.MethodDelete, "/tags/" + tagID, nil, rbac.TagsDelete},
		{"GET /contents/:id/categories", http.MethodGet, "/contents/" + contentID + "/categories", nil, rbac.ContentRead},
		{"PUT /contents/:id/categories", http.MethodPut, "/contents/" + contentID + "/categories", map[string]any{"categories": []string{}}, rbac.ContentUpdate},
		{"GET /contents/:id/tags", http.MethodGet, "/contents/" + contentID + "/tags", nil, rbac.ContentRead},
		{"PUT /contents/:id/tags", http.MethodPut, "/contents/" + contentID + "/tags", map[string]any{"tags": []string{}}, rbac.ContentUpdate},
	}
}

// e2eFixture is a category, a tag and a content that links to both.
type e2eFixture struct {
	category e2eCategory
	tag      e2eTag
	content  e2eContent
}

// fixture creates a fixture through the admin session. prefix keeps slugs
// unique across journeys.
func (e *e2eEnv) fixture(t *testing.T, admin *e2eSession, prefix string) e2eFixture {
	t.Helper()
	f := e2eFixture{
		category: e.createCategory(t, admin, prefix+" category", prefix+"-category", nil),
		tag:      e.createTag(t, admin, prefix+" tag", prefix+"-tag"),
		content:  e.createContent(t, admin, prefix+"-content"),
	}
	e.link(t, admin, f.content.ID, []string{f.category.ID}, []string{f.tag.ID})
	return f
}

// e2eRequireMatrix sends every route as session s and requires 200 for each
// read whose permission is in held and 403 FORBIDDEN for everything else. It
// holds no write permission: every write must be denied and change nothing.
func e2eRequireMatrix(t *testing.T, env *e2eEnv, s *e2eSession, held []rbac.Permission, routes []e2eRoute) {
	t.Helper()
	env.requireUnchanged(t, "requests of "+s.user.email, func() {
		for _, r := range routes {
			t.Run(r.name, func(t *testing.T) {
				resp := env.do(s, r.method, r.path, r.body)
				if slices.Contains(held, r.perm) {
					if r.write() {
						t.Fatalf("matrix does not cover the allowed write %s", r.name)
					}
					resp.want(t, http.StatusOK)
					return
				}
				resp.wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
			})
		}
	})
}

// e2eRole is the part of a role object the test reads.
type e2eRole struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	IsSystem    bool     `json:"is_system"`
	Permissions []string `json:"permissions"`
}

func TestIntegrationTaxonomyAcceptance(t *testing.T) {
	env := e2eSetup(t)

	adminUser := env.newUser(t, "e2e-admin@example.test")
	editorUser := env.newUser(t, "e2e-editor@example.test")
	viewerUser := env.newUser(t, "e2e-viewer@example.test")
	noRoleUser := env.newUser(t, "e2e-norole@example.test")
	categoryReaderUser := env.newUser(t, "e2e-category-reader@example.test")
	contentReaderUser := env.newUser(t, "e2e-content-reader@example.test")

	// The product bootstrap seeds the catalog and the system roles and grants
	// admin to the first user. Every other assignment goes through the API.
	env.bootstrapAdmin(t, adminUser.email)
	admin := env.login(t, adminUser)

	var systemRoles = map[string]e2eRole{}
	t.Run("setup/bootstrap catalog and system roles", func(t *testing.T) {
		var permissions []struct{ Name string }
		env.do(admin, http.MethodGet, "/permissions", nil).want(t, http.StatusOK).data(t, &permissions)
		if len(permissions) != len(rbac.Catalog()) {
			t.Fatalf("catalog has %d permissions in the API and %d in code", len(permissions), len(rbac.Catalog()))
		}
		for _, p := range permissions {
			if !rbac.IsCataloged(rbac.Permission(p.Name)) {
				t.Fatalf("API lists an unknown permission %q", p.Name)
			}
		}
		var roles []e2eRole
		env.do(admin, http.MethodGet, "/roles", nil).want(t, http.StatusOK).data(t, &roles)
		for _, role := range roles {
			systemRoles[role.Name] = role
		}
		for _, want := range rbactest.Roles() {
			got, ok := systemRoles[want.Name]
			if !ok || !got.IsSystem {
				t.Fatalf("system role %s missing", want.Name)
			}
			var names []string
			for _, p := range want.Permissions {
				names = append(names, string(p))
			}
			slices.Sort(names)
			if !slices.Equal(got.Permissions, names) {
				t.Fatalf("system role %s has the wrong permission set", want.Name)
			}
		}
	})
	if t.Failed() {
		t.FailNow()
	}

	assign := func(t *testing.T, u e2eUser, roleIDs ...string) {
		t.Helper()
		env.do(admin, http.MethodPut, "/users/"+u.id+"/roles", map[string][]string{"roles": roleIDs}).want(t, http.StatusOK)
	}
	customRole := func(t *testing.T, name string, permissions ...string) string {
		t.Helper()
		var role e2eRole
		env.do(admin, http.MethodPost, "/roles", map[string]string{"name": name, "description": "e2e"}).want(t, http.StatusCreated).data(t, &role)
		env.do(admin, http.MethodPut, "/roles/"+role.ID+"/permissions", map[string][]string{"permissions": permissions}).want(t, http.StatusOK)
		return role.ID
	}
	assign(t, editorUser, systemRoles[rbactest.Editor].ID)
	assign(t, viewerUser, systemRoles[rbactest.Viewer].ID)
	assign(t, categoryReaderUser, customRole(t, "e2e categories reader", string(rbac.CategoriesList), string(rbac.CategoriesRead)))
	assign(t, contentReaderUser, customRole(t, "e2e content reader", string(rbac.ContentRead)))

	editor := env.login(t, editorUser)
	viewer := env.login(t, viewerUser)
	noRole := env.login(t, noRoleUser)
	categoryReader := env.login(t, categoryReaderUser)
	contentReader := env.login(t, contentReaderUser)

	t.Run("journey1 not logged in gets 401 on every taxonomy route", func(t *testing.T) {
		fx := env.fixture(t, admin, "j1")
		routes := e2eTaxonomyRoutes(fx.category.ID, fx.tag.ID, fx.content.ID)
		if len(routes) != 15 {
			t.Fatalf("route table has %d routes, want 15", len(routes))
		}
		env.requireUnchanged(t, "requests without a session", func() {
			for _, r := range routes {
				t.Run(r.name, func(t *testing.T) {
					env.do(nil, r.method, r.path, r.body).wantError(t, http.StatusUnauthorized, "UNAUTHORIZED", "", "")
					env.do(nil, r.method, r.path, r.body, e2eCookieValue("not-a-session")).wantError(t, http.StatusUnauthorized, "UNAUTHORIZED", "", "")
				})
			}
		})
	})

	t.Run("journey2 admin", func(t *testing.T) { e2eJourneyAdmin(t, env, admin) })

	t.Run("journey3 CSRF and Origin leave data unchanged", func(t *testing.T) {
		fx := env.fixture(t, admin, "j3")
		variants := []struct {
			name string
			opts []e2eOption
		}{
			{"missing token", []e2eOption{e2eNoCSRF()}},
			{"wrong token", []e2eOption{e2eCSRF(strings.Repeat("A", 43))}},
			{"short token", []e2eOption{e2eCSRF("x")}},
			{"foreign origin", []e2eOption{e2eOriginIs("https://evil.example")}},
			{"origin null", []e2eOption{e2eOriginIs("null")}},
			{"no origin and no referer", []e2eOption{e2eNoOrigin()}},
			{"no origin and foreign referer", []e2eOption{e2eNoOrigin(), e2eRefererIs("https://evil.example/page")}},
		}
		for _, r := range e2eTaxonomyRoutes(fx.category.ID, fx.tag.ID, fx.content.ID) {
			if !r.write() {
				continue
			}
			for _, v := range variants {
				t.Run(r.name+"/"+v.name, func(t *testing.T) {
					env.requireUnchanged(t, r.name+" with "+v.name, func() {
						env.do(admin, r.method, r.path, r.body, v.opts...).wantError(t, http.StatusForbidden, "FORBIDDEN", "", "")
					})
				})
			}
		}
		// The links the rejected PUTs would have cleared are still there.
		if got := env.categoryIDsOf(t, admin, fx.content.ID); !slices.Equal(got, []string{fx.category.ID}) {
			t.Fatal("category links changed")
		}
		if got := env.tagIDsOf(t, admin, fx.content.ID); !slices.Equal(got, []string{fx.tag.ID}) {
			t.Fatal("tag links changed")
		}
	})

	t.Run("journey4 editor manages categories tags and links", func(t *testing.T) {
		fx := env.fixture(t, admin, "j4")
		category := env.createCategory(t, editor, "Editor category", "j4-editor-category", nil)
		var patched e2eCategory
		env.do(editor, http.MethodPatch, "/categories/"+category.ID, map[string]string{"name": "Editor renamed"}).want(t, http.StatusOK).data(t, &patched)
		if patched.Name != "Editor renamed" || patched.Slug != category.Slug {
			t.Fatal("PATCH category did not apply exactly the sent field")
		}
		tag := env.createTag(t, editor, "Editor tag", "j4-editor-tag")
		var patchedTag e2eTag
		env.do(editor, http.MethodPatch, "/tags/"+tag.ID, map[string]string{"name": "Editor tag renamed"}).want(t, http.StatusOK).data(t, &patchedTag)
		if patchedTag.Name != "Editor tag renamed" || patchedTag.Slug != tag.Slug {
			t.Fatal("PATCH tag did not apply exactly the sent field")
		}

		// content.update lets the editor replace the links of a content that
		// the admin created.
		env.do(editor, http.MethodPut, "/contents/"+fx.content.ID+"/categories", map[string][]string{"categories": {fx.category.ID, category.ID}}).want(t, http.StatusOK)
		env.do(editor, http.MethodPut, "/contents/"+fx.content.ID+"/tags", map[string][]string{"tags": {tag.ID}}).want(t, http.StatusOK)
		if got := env.categoryIDsOf(t, editor, fx.content.ID); !slices.Equal(e2eSorted(got...), e2eSorted(fx.category.ID, category.ID)) {
			t.Fatal("editor did not set the category links")
		}
		if got := env.tagIDsOf(t, editor, fx.content.ID); !slices.Equal(got, []string{tag.ID}) {
			t.Fatal("editor did not set the tag links")
		}
		var tree []e2eNode
		env.do(editor, http.MethodGet, "/categories/tree", nil).want(t, http.StatusOK).data(t, &tree)
		if e2eFind(tree, category.ID) == nil {
			t.Fatal("tree does not show the category of the editor")
		}
		env.do(editor, http.MethodGet, "/categories", nil).want(t, http.StatusOK)
		env.do(editor, http.MethodGet, "/categories/"+category.ID, nil).want(t, http.StatusOK)
		env.do(editor, http.MethodGet, "/tags", nil).want(t, http.StatusOK)
		env.do(editor, http.MethodGet, "/tags/"+tag.ID, nil).want(t, http.StatusOK)

		env.do(editor, http.MethodDelete, "/categories/"+category.ID, nil).want(t, http.StatusNoContent)
		env.do(editor, http.MethodDelete, "/tags/"+tag.ID, nil).want(t, http.StatusNoContent)
		if got := env.categoryIDsOf(t, admin, fx.content.ID); !slices.Equal(got, []string{fx.category.ID}) {
			t.Fatal("deleting the category left its link")
		}
		if got := env.tagIDsOf(t, admin, fx.content.ID); len(got) != 0 {
			t.Fatal("deleting the tag left its link")
		}
	})

	t.Run("journey5 viewer reads and cannot write", func(t *testing.T) {
		fx := env.fixture(t, admin, "j5")
		routes := e2eTaxonomyRoutes(fx.category.ID, fx.tag.ID, fx.content.ID)
		e2eRequireMatrix(t, env, viewer, []rbac.Permission{rbac.CategoriesList, rbac.CategoriesRead, rbac.TagsList, rbac.TagsRead, rbac.ContentRead}, routes)
		var tree []e2eNode
		env.do(viewer, http.MethodGet, "/categories/tree", nil).want(t, http.StatusOK).data(t, &tree)
		if e2eFind(tree, fx.category.ID) == nil {
			t.Fatal("viewer does not see the category in the tree")
		}
		if got := env.categoryIDsOf(t, viewer, fx.content.ID); !slices.Equal(got, []string{fx.category.ID}) {
			t.Fatal("viewer does not read the category links")
		}
		if got := env.tagIDsOf(t, viewer, fx.content.ID); !slices.Equal(got, []string{fx.tag.ID}) {
			t.Fatal("viewer does not read the tag links")
		}
	})

	t.Run("journey6 user without a role gets 403 everywhere", func(t *testing.T) {
		fx := env.fixture(t, admin, "j6")
		ids := map[string][3]string{
			"existing ids":    {fx.category.ID, fx.tag.ID, fx.content.ID},
			"malformed ids":   {"not-a-uuid", "not-a-uuid", "not-a-uuid"},
			"nonexistent ids": {e2eUnknownID, e2eUnknownID, e2eUnknownID},
		}
		for _, name := range []string{"existing ids", "malformed ids", "nonexistent ids"} {
			t.Run(name, func(t *testing.T) {
				e2eRequireMatrix(t, env, noRole, nil, e2eTaxonomyRoutes(ids[name][0], ids[name][1], ids[name][2]))
			})
		}
	})

	t.Run("journey7 custom roles", func(t *testing.T) {
		fx := env.fixture(t, admin, "j7")
		routes := e2eTaxonomyRoutes(fx.category.ID, fx.tag.ID, fx.content.ID)
		t.Run("categories.list and read only", func(t *testing.T) {
			e2eRequireMatrix(t, env, categoryReader, []rbac.Permission{rbac.CategoriesList, rbac.CategoriesRead}, routes)
			var tree []e2eNode
			env.do(categoryReader, http.MethodGet, "/categories/tree", nil).want(t, http.StatusOK).data(t, &tree)
			if e2eFind(tree, fx.category.ID) == nil {
				t.Fatal("categories.read does not show the category")
			}
		})
		t.Run("content.read only", func(t *testing.T) {
			e2eRequireMatrix(t, env, contentReader, []rbac.Permission{rbac.ContentRead}, routes)
			if got := env.categoryIDsOf(t, contentReader, fx.content.ID); !slices.Equal(got, []string{fx.category.ID}) {
				t.Fatal("content.read does not read the category links")
			}
			if got := env.tagIDsOf(t, contentReader, fx.content.ID); !slices.Equal(got, []string{fx.tag.ID}) {
				t.Fatal("content.read does not read the tag links")
			}
		})
	})
}

// e2eFind returns the node with the id anywhere in the forest, or nil.
func e2eFind(nodes []e2eNode, id string) *e2eNode {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
		if found := e2eFind(nodes[i].Children, id); found != nil {
			return found
		}
	}
	return nil
}

// e2eFlatten counts every node of the forest.
func e2eFlatten(nodes []e2eNode) int {
	n := 0
	for _, node := range nodes {
		n += 1 + e2eFlatten(node.Children)
	}
	return n
}

// e2eRequireOrdered requires every sibling list of the forest to be ordered by
// sort_order, then name, then id, byte-wise like the C collation of the API.
func e2eRequireOrdered(t *testing.T, nodes []e2eNode) {
	t.Helper()
	for i := range nodes {
		if i > 0 {
			prev, cur := nodes[i-1], nodes[i]
			c := prev.SortOrder - cur.SortOrder
			if c == 0 {
				c = strings.Compare(prev.Name, cur.Name)
			}
			if c == 0 {
				c = strings.Compare(prev.ID, cur.ID)
			}
			if c >= 0 {
				t.Fatalf("siblings %q and %q are not ordered by sort_order, name, id", prev.Name, cur.Name)
			}
		}
		e2eRequireOrdered(t, nodes[i].Children)
	}
}

func e2eChildIDs(n *e2eNode) []string {
	ids := []string{}
	for _, c := range n.Children {
		ids = append(ids, c.ID)
	}
	return ids
}

// e2eJourneyAdmin is journey 2: everything the admin does, in dependency
// order. A failed step stops the journey because later steps rely on it.
func e2eJourneyAdmin(t *testing.T, env *e2eEnv, admin *e2eSession) {
	var (
		rootA, rootB, mid, zed, leaf, twinHigh, twinLow e2eCategory
		tagOne, tagTwo                                  e2eTag
		c1, c2, c3                                      e2eContent
	)
	steps := []struct {
		name string
		fn   func(t *testing.T)
	}{
		{"tree of three levels in creation order", func(t *testing.T) {
			// New categories go to the end of their level, so creation order is the tree order.
			rootB = env.createCategory(t, admin, "Root B", "j2-root-b", nil)
			rootA = env.createCategory(t, admin, "Root A", "j2-root-a", nil)
			zed = env.createCategory(t, admin, "Zed", "j2-zed", &rootA.ID)
			mid = env.createCategory(t, admin, "Mid", "j2-mid", &rootA.ID)
			leaf = env.createCategory(t, admin, "Leaf", "j2-leaf", &mid.ID)
			// Two siblings with the same name stay in creation order.
			twinHigh = env.createCategory(t, admin, "Twin", "j2-twin-1", &rootB.ID)
			twinLow = env.createCategory(t, admin, "Twin", "j2-twin-2", &rootB.ID)

			var tree []e2eNode
			env.do(admin, http.MethodGet, "/categories/tree", nil).want(t, http.StatusOK).data(t, &tree)
			e2eRequireOrdered(t, tree)
			nodeA, nodeB := e2eFind(tree, rootA.ID), e2eFind(tree, rootB.ID)
			if nodeA == nil || nodeB == nil || nodeA.ParentID != nil || nodeB.ParentID != nil {
				t.Fatal("roots missing from the tree or not roots")
			}
			indexOf := func(id string) int {
				return slices.IndexFunc(tree, func(n e2eNode) bool { return n.ID == id })
			}
			if indexOf(rootB.ID) < 0 || indexOf(rootB.ID) > indexOf(rootA.ID) {
				t.Fatal("Root B was created first and must come before Root A")
			}
			if got := e2eChildIDs(nodeA); !slices.Equal(got, []string{zed.ID, mid.ID}) {
				t.Fatalf("children of Root A = %d nodes in the wrong order, want Zed then Mid", len(got))
			}
			nodeMid := e2eFind(nodeA.Children, mid.ID)
			if got := e2eChildIDs(nodeMid); !slices.Equal(got, []string{leaf.ID}) {
				t.Fatal("Leaf is not the only child of Mid")
			}
			if nodeLeaf := e2eFind(nodeMid.Children, leaf.ID); nodeLeaf == nil || nodeLeaf.Children == nil || len(nodeLeaf.Children) != 0 {
				t.Fatal("Leaf must have an empty, non-null children list")
			}
			if got := e2eChildIDs(nodeB); !slices.Equal(got, []string{twinHigh.ID, twinLow.ID}) {
				t.Fatal("twins are not in creation order")
			}

			var all e2ePage[e2eCategory]
			env.do(admin, http.MethodGet, "/categories?per_page=100", nil).want(t, http.StatusOK).data(t, &all)
			if all.Pagination.Total != len(all.Items) || e2eFlatten(tree) != all.Pagination.Total {
				t.Fatal("tree and list disagree on the number of categories")
			}
			for i := 1; i < len(all.Items); i++ {
				p, c := all.Items[i-1], all.Items[i]
				if cmp := strings.Compare(p.Name, c.Name); cmp > 0 || cmp == 0 && p.ID >= c.ID {
					t.Fatal("GET /categories is not ordered by name, id")
				}
			}
			var one e2eCategory
			env.do(admin, http.MethodGet, "/categories/"+leaf.ID, nil).want(t, http.StatusOK).data(t, &one)
			if one.ID != leaf.ID || one.ParentID == nil || *one.ParentID != mid.ID {
				t.Fatal("GET /categories/:id returned the wrong category")
			}
		}},
		{"tags ordered by name, id", func(t *testing.T) {
			tagTwo = env.createTag(t, admin, "Tag Two", "j2-tag-two")
			tagOne = env.createTag(t, admin, "Tag One", "j2-tag-one")
			var all e2ePage[e2eTag]
			env.do(admin, http.MethodGet, "/tags?per_page=100", nil).want(t, http.StatusOK).data(t, &all)
			if all.Pagination.Total != len(all.Items) {
				t.Fatal("tag total does not match the items of one page")
			}
			for i := 1; i < len(all.Items); i++ {
				p, c := all.Items[i-1], all.Items[i]
				if cmp := strings.Compare(p.Name, c.Name); cmp > 0 || cmp == 0 && p.ID >= c.ID {
					t.Fatal("GET /tags is not ordered by name, id")
				}
			}
			var one e2eTag
			env.do(admin, http.MethodGet, "/tags/"+tagOne.ID, nil).want(t, http.StatusOK).data(t, &one)
			if one.ID != tagOne.ID || one.Slug != "j2-tag-one" {
				t.Fatal("GET /tags/:id returned the wrong tag")
			}
		}},
		{"contents and their links", func(t *testing.T) {
			c1 = env.createContent(t, admin, "j2-content-1")
			c2 = env.createContent(t, admin, "j2-content-2")
			c3 = env.createContent(t, admin, "j2-content-3")
			// c2 is linked in an order that differs from name order.
			env.link(t, admin, c1.ID, []string{rootA.ID}, []string{tagOne.ID})
			env.link(t, admin, c2.ID, []string{zed.ID, mid.ID}, []string{tagTwo.ID, tagOne.ID})
			env.link(t, admin, c3.ID, []string{mid.ID}, []string{tagTwo.ID})
			if got := env.categoryIDsOf(t, admin, c2.ID); !slices.Equal(got, []string{mid.ID, zed.ID}) {
				t.Fatal("category links are not ordered by name, id")
			}
			if got := env.tagIDsOf(t, admin, c2.ID); !slices.Equal(got, []string{tagOne.ID, tagTwo.ID}) {
				t.Fatal("tag links are not ordered by name, id")
			}
			// PUT answers with the new set, as GET does.
			var put []e2eCategory
			env.do(admin, http.MethodPut, "/contents/"+c1.ID+"/categories", map[string][]string{"categories": {rootA.ID, mid.ID}}).want(t, http.StatusOK).data(t, &put)
			if len(put) != 2 || put[0].ID != mid.ID || put[1].ID != rootA.ID {
				t.Fatal("PUT categories did not return the new set ordered by name, id")
			}
			env.link(t, admin, c1.ID, []string{rootA.ID}, []string{tagOne.ID}) // back to the planned state
		}},
		{"filters combine with AND and match direct links only", func(t *testing.T) {
			cases := []struct {
				name, query string
				want        []string
			}{
				{"category only, not its descendants", "category_id=" + rootA.ID, e2eSorted(c1.ID)},
				{"category with a child below it", "category_id=" + mid.ID, e2eSorted(c2.ID, c3.ID)},
				{"second category of a content", "category_id=" + zed.ID, e2eSorted(c2.ID)},
				{"category nobody is linked to", "category_id=" + leaf.ID, e2eSorted()},
				{"tag one", "tag_id=" + tagOne.ID, e2eSorted(c1.ID, c2.ID)},
				{"tag two", "tag_id=" + tagTwo.ID, e2eSorted(c2.ID, c3.ID)},
				{"AND category and tag", "category_id=" + mid.ID + "&tag_id=" + tagOne.ID, e2eSorted(c2.ID)},
				{"AND matching two", "category_id=" + mid.ID + "&tag_id=" + tagTwo.ID, e2eSorted(c2.ID, c3.ID)},
				{"AND matching none", "category_id=" + rootA.ID + "&tag_id=" + tagTwo.ID, e2eSorted()},
				{"unknown category", "category_id=" + e2eUnknownID, e2eSorted()},
				{"unknown tag", "tag_id=" + e2eUnknownID, e2eSorted()},
				{"repeated category uses the first", "category_id=" + rootA.ID + "&category_id=" + mid.ID, e2eSorted(c1.ID)},
				{"repeated category uses the first, reversed", "category_id=" + mid.ID + "&category_id=" + rootA.ID, e2eSorted(c2.ID, c3.ID)},
				{"repeated tag uses the first", "tag_id=" + tagTwo.ID + "&tag_id=" + tagOne.ID, e2eSorted(c2.ID, c3.ID)},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					if got := env.filteredContentIDs(t, admin, tc.query); !slices.Equal(got, tc.want) {
						t.Fatalf("filter %q returned %d contents, want %d", tc.query, len(got), len(tc.want))
					}
				})
			}
			env.do(admin, http.MethodGet, "/contents?category_id=not-a-uuid", nil).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "category_id", "uuid")
			env.do(admin, http.MethodGet, "/contents?tag_id=", nil).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "tag_id", "uuid")
		}},
		{"409 for duplicate slug, cycle and category with children", func(t *testing.T) {
			env.requireUnchanged(t, "conflicting writes", func() {
				conflict := func(resp e2eResp) { resp.wantError(t, http.StatusConflict, "CONFLICT", "", "") }
				conflict(env.do(admin, http.MethodPost, "/categories", map[string]string{"name": "Dup", "slug": rootA.Slug}))
				conflict(env.do(admin, http.MethodPatch, "/categories/"+zed.ID, map[string]string{"slug": rootA.Slug}))
				conflict(env.do(admin, http.MethodPost, "/tags", map[string]string{"name": "Dup", "slug": tagOne.Slug}))
				conflict(env.do(admin, http.MethodPatch, "/tags/"+tagTwo.ID, map[string]string{"slug": tagOne.Slug}))
				// Under a descendant, under itself and under a grandchild.
				conflict(env.do(admin, http.MethodPatch, "/categories/"+rootA.ID, map[string]any{"parent_id": leaf.ID}))
				conflict(env.do(admin, http.MethodPatch, "/categories/"+rootA.ID, map[string]any{"parent_id": rootA.ID}))
				conflict(env.do(admin, http.MethodPatch, "/categories/"+mid.ID, map[string]any{"parent_id": leaf.ID}))
				conflict(env.do(admin, http.MethodDelete, "/categories/"+rootA.ID, nil))
				conflict(env.do(admin, http.MethodDelete, "/categories/"+mid.ID, nil))
				// A parent that does not exist is a validation error, not a conflict.
				env.do(admin, http.MethodPatch, "/categories/"+rootB.ID, map[string]any{"parent_id": e2eUnknownID}).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "parent_id", "exists")
				env.do(admin, http.MethodPost, "/categories", map[string]any{"name": "Orphan", "slug": "j2-orphan", "parent_id": e2eUnknownID}).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "parent_id", "exists")
			})
			env.do(admin, http.MethodGet, "/categories/"+rootA.ID, nil).want(t, http.StatusOK)
			// Category and tag slugs are separate namespaces.
			shared := env.createTag(t, admin, "Same slug as a category", rootA.Slug)
			env.do(admin, http.MethodDelete, "/tags/"+shared.ID, nil).want(t, http.StatusNoContent)
		}},
		{"PATCH category keeps unsent fields and null parent makes a root", func(t *testing.T) {
			p := env.createCategory(t, admin, "Patchy", "j2-patchy", &rootB.ID)
			env.requireUnchanged(t, "invalid PATCH bodies", func() {
				env.do(admin, http.MethodPatch, "/categories/"+p.ID, map[string]any{"name": nil}).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "name", "required")
				env.do(admin, http.MethodPatch, "/categories/"+p.ID, map[string]any{"slug": nil}).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "slug", "required")
				env.do(admin, http.MethodPatch, "/categories/"+p.ID, map[string]any{}).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "", "")
			})
			var renamed e2eCategory
			env.do(admin, http.MethodPatch, "/categories/"+p.ID, map[string]string{"name": "Patched"}).want(t, http.StatusOK).data(t, &renamed)
			if renamed.Name != "Patched" || renamed.Slug != p.Slug || renamed.ParentID == nil || *renamed.ParentID != rootB.ID {
				t.Fatal("PATCH changed a field that was not sent")
			}
			var root e2eCategory
			env.do(admin, http.MethodPatch, "/categories/"+p.ID, map[string]any{"parent_id": nil}).want(t, http.StatusOK).data(t, &root)
			if root.ParentID != nil || root.Name != "Patched" || root.Slug != p.Slug {
				t.Fatal("parent_id null did not make the category a root")
			}
			env.do(admin, http.MethodDelete, "/categories/"+p.ID, nil).want(t, http.StatusNoContent)
			env.do(admin, http.MethodGet, "/categories/"+p.ID, nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
		}},
		{"unknown id in a link list is 400 exists and changes nothing", func(t *testing.T) {
			env.requireUnchanged(t, "PUT with an unknown id", func() {
				env.do(admin, http.MethodPut, "/contents/"+c1.ID+"/categories", map[string][]string{"categories": {mid.ID, e2eUnknownID}}).
					wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "categories", "exists")
				env.do(admin, http.MethodPut, "/contents/"+c1.ID+"/tags", map[string][]string{"tags": {tagTwo.ID, e2eUnknownID}}).
					wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "tags", "exists")
			})
			if got := env.categoryIDsOf(t, admin, c1.ID); !slices.Equal(got, []string{rootA.ID}) {
				t.Fatal("rejected PUT changed the category links")
			}
			if got := env.tagIDsOf(t, admin, c1.ID); !slices.Equal(got, []string{tagOne.ID}) {
				t.Fatal("rejected PUT changed the tag links")
			}
		}},
		{"deleting an attached category and tag removes links, not the content", func(t *testing.T) {
			doomedCategory := env.createCategory(t, admin, "Disposable", "j2-disposable", nil)
			doomedTag := env.createTag(t, admin, "Disposable", "j2-disposable")
			attached := env.createContent(t, admin, "j2-content-attached")
			env.link(t, admin, attached.ID, []string{doomedCategory.ID, zed.ID}, []string{doomedTag.ID, tagOne.ID})

			env.do(admin, http.MethodDelete, "/categories/"+doomedCategory.ID, nil).want(t, http.StatusNoContent)
			env.do(admin, http.MethodDelete, "/tags/"+doomedTag.ID, nil).want(t, http.StatusNoContent)

			if got := env.categoryIDsOf(t, admin, attached.ID); !slices.Equal(got, []string{zed.ID}) {
				t.Fatal("the deleted category is still linked")
			}
			if got := env.tagIDsOf(t, admin, attached.ID); !slices.Equal(got, []string{tagOne.ID}) {
				t.Fatal("the deleted tag is still linked")
			}
			if n := env.count(t, `SELECT count(*) FROM content_categories WHERE category_id = $1::uuid`, doomedCategory.ID); n != 0 {
				t.Fatal("link rows of the deleted category remain")
			}
			if n := env.count(t, `SELECT count(*) FROM content_tags WHERE tag_id = $1::uuid`, doomedTag.ID); n != 0 {
				t.Fatal("link rows of the deleted tag remain")
			}
			var kept e2eContent
			env.do(admin, http.MethodGet, "/contents/"+attached.ID, nil).want(t, http.StatusOK).data(t, &kept)
			if kept.ID != attached.ID {
				t.Fatal("the content did not survive")
			}
			env.do(admin, http.MethodGet, "/categories/"+doomedCategory.ID, nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
			env.do(admin, http.MethodGet, "/tags/"+doomedTag.ID, nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
			env.do(admin, http.MethodDelete, "/categories/"+doomedCategory.ID, nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
		}},
		{"missing and malformed content id", func(t *testing.T) {
			env.requireUnchanged(t, "requests for a missing content", func() {
				for _, kind := range []string{"categories", "tags"} {
					env.do(admin, http.MethodGet, "/contents/"+e2eUnknownID+"/"+kind, nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
					// 404 comes before the check of the ids in the body.
					env.do(admin, http.MethodPut, "/contents/"+e2eUnknownID+"/"+kind, map[string][]string{kind: {e2eUnknownID}}).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
					env.do(admin, http.MethodGet, "/contents/not-a-uuid/"+kind, nil).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "id", "uuid")
					env.do(admin, http.MethodPut, "/contents/not-a-uuid/"+kind, map[string][]string{kind: {}}).wantError(t, http.StatusBadRequest, "VALIDATION_ERROR", "id", "uuid")
				}
			})
		}},
		{"soft-deleted content is 404 before exists and leaves the filters", func(t *testing.T) {
			gone := env.createContent(t, admin, "j2-content-gone")
			env.link(t, admin, gone.ID, []string{zed.ID}, []string{tagOne.ID})
			if got := env.filteredContentIDs(t, admin, "category_id="+zed.ID); !slices.Contains(got, gone.ID) {
				t.Fatal("the live content is not listed by the category filter")
			}
			env.do(admin, http.MethodDelete, "/contents/"+gone.ID, nil).want(t, http.StatusNoContent)

			env.requireUnchanged(t, "requests for a soft-deleted content", func() {
				env.do(admin, http.MethodGet, "/contents/"+gone.ID, nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
				for _, kind := range []string{"categories", "tags"} {
					env.do(admin, http.MethodGet, "/contents/"+gone.ID+"/"+kind, nil).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
					// With a body naming an id that does not exist: still 404, not 400 exists.
					env.do(admin, http.MethodPut, "/contents/"+gone.ID+"/"+kind, map[string][]string{kind: {e2eUnknownID}}).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
					env.do(admin, http.MethodPut, "/contents/"+gone.ID+"/"+kind, map[string][]string{kind: {}}).wantError(t, http.StatusNotFound, "NOT_FOUND", "", "")
				}
			})
			if got := env.filteredContentIDs(t, admin, "category_id="+zed.ID); slices.Contains(got, gone.ID) || !slices.Contains(got, c2.ID) {
				t.Fatal("the category filter must drop the soft-deleted content and keep the live one")
			}
			if got := env.filteredContentIDs(t, admin, "tag_id="+tagOne.ID); slices.Contains(got, gone.ID) {
				t.Fatal("the tag filter lists the soft-deleted content")
			}
		}},
	}
	for _, step := range steps {
		if !t.Run(step.name, step.fn) {
			t.Fatalf("journey 2 stopped: step %q failed", step.name)
		}
	}
}

// TestIntegrationTaxonomyConcurrentReparent is journey 8: two PATCH requests
// that move A under B and B under A start together through the router. The
// advisory lock of the repository lets exactly one win; the other one would
// close a cycle and is a 409. Each round uses a fresh pair so one schema and
// one login serve several rounds.
func TestIntegrationTaxonomyConcurrentReparent(t *testing.T) {
	env := e2eSetup(t)
	adminUser := env.newUser(t, "e2e-concurrent-admin@example.test")
	env.bootstrapAdmin(t, adminUser.email)
	admin := env.login(t, adminUser)

	const rounds = 5
	type pair struct{ a, b e2eCategory }
	pairs := make([]pair, rounds)
	for i := range pairs {
		pairs[i] = pair{
			a: env.createCategory(t, admin, fmt.Sprintf("Concurrent A %d", i), fmt.Sprintf("conc-a-%d", i), nil),
			b: env.createCategory(t, admin, fmt.Sprintf("Concurrent B %d", i), fmt.Sprintf("conc-b-%d", i), nil),
		}
	}
	// A bystander tree that must stay reachable.
	bystander := env.createCategory(t, admin, "Bystander", "conc-bystander", nil)
	env.createCategory(t, admin, "Bystander child", "conc-bystander-child", &bystander.ID)
	const total = rounds*2 + 2

	// Open the connections up front so the two requests are not staggered by
	// connection setup.
	conns := make([]interface{ Release() }, 0, 4)
	for range 4 {
		conn, err := env.pool.Acquire(env.ctx)
		if err != nil {
			t.Fatal("cannot warm the pool")
		}
		conns = append(conns, conn)
	}
	for _, c := range conns {
		c.Release()
	}

	for i, p := range pairs {
		results := e2eRunTogether(
			func() e2eResp {
				return env.do(admin, http.MethodPatch, "/categories/"+p.a.ID, map[string]any{"parent_id": p.b.ID})
			},
			func() e2eResp {
				return env.do(admin, http.MethodPatch, "/categories/"+p.b.ID, map[string]any{"parent_id": p.a.ID})
			},
		)
		ok, conflict := 0, 0
		for _, r := range results {
			switch r.status {
			case http.StatusOK:
				ok++
			case http.StatusConflict:
				r.wantError(t, http.StatusConflict, "CONFLICT", "", "")
				conflict++
			default:
				t.Fatalf("round %d: PATCH answered %d, want 230 or 409", i, r.status)
			}
		}
		if ok != 1 || conflict != 1 {
			t.Fatalf("round %d: %d x 200 and %d x 409, want exactly one of each", i, ok, conflict)
		}
	}

	var all e2ePage[e2eCategory]
	env.do(admin, http.MethodGet, "/categories?per_page=100", nil).want(t, http.StatusOK).data(t, &all)
	if len(all.Items) != total || all.Pagination.Total != total {
		t.Fatalf("categories listed = %d (total %d), want %d", len(all.Items), all.Pagination.Total, total)
	}
	parent := map[string]*string{}
	for _, c := range all.Items {
		parent[c.ID] = c.ParentID
	}
	// Following parents from any category must end at a root within total steps.
	for id := range parent {
		cur, steps := id, 0
		for parent[cur] != nil {
			cur = *parent[cur]
			if steps++; steps > total {
				t.Fatal("a category has a cycle in its ancestors")
			}
		}
	}
	for i, p := range pairs {
		aUnderB := parent[p.a.ID] != nil && *parent[p.a.ID] == p.b.ID
		bUnderA := parent[p.b.ID] != nil && *parent[p.b.ID] == p.a.ID
		if aUnderB == bUnderA {
			t.Fatalf("round %d: A and B must be in exactly one parent relation", i)
		}
		if aUnderB && parent[p.b.ID] != nil || bUnderA && parent[p.a.ID] != nil {
			t.Fatalf("round %d: the winner's new parent must be a root", i)
		}
	}
	// Every category is reachable exactly once from the roots of the tree.
	var tree []e2eNode
	env.do(admin, http.MethodGet, "/categories/tree", nil).want(t, http.StatusOK).data(t, &tree)
	seen := map[string]bool{}
	var walk func(nodes []e2eNode)
	walk = func(nodes []e2eNode) {
		for _, n := range nodes {
			if seen[n.ID] {
				t.Fatalf("category appears twice in the tree")
			}
			seen[n.ID] = true
			walk(n.Children)
		}
	}
	walk(tree)
	if len(seen) != total {
		t.Fatalf("tree reaches %d categories, want %d", len(seen), total)
	}
	e2eRequireOrdered(t, tree)
}

// e2eRunTogether starts every fn on its own goroutine after all of them are
// ready and returns their responses in order. A barrier, not a sleep, makes
// them start together.
func e2eRunTogether(fns ...func() e2eResp) []e2eResp {
	results := make([]e2eResp, len(fns))
	start := make(chan struct{})
	ready := make(chan struct{}, len(fns))
	done := make(chan struct{}, len(fns))
	for i, fn := range fns {
		go func() {
			ready <- struct{}{}
			<-start
			results[i] = fn()
			done <- struct{}{}
		}()
	}
	for range fns {
		<-ready
	}
	close(start)
	for range fns {
		<-done
	}
	return results
}
