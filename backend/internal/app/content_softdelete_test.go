package app

import (
	"encoding/json"
	"net/http"
	"testing"

	"golang-core/backend/internal/modules/rbac"
)

var softDeleteRoutes = []authzRoute{
	{"undelete", http.MethodPost, "/api/v1/contents/{id}/undelete", "", rbac.ContentRestore, http.StatusOK},
	{"purge", http.MethodDelete, "/api/v1/contents/{id}/purge", "", rbac.ContentPurge, http.StatusNoContent},
	{"list deleted", http.MethodGet, "/api/v1/contents/deleted", "", rbac.ContentRestore, http.StatusOK},
}

func TestSoftDeleteRoutesNeedTheirPermission(t *testing.T) {
	for _, r := range softDeleteRoutes {
		t.Run(r.name, func(t *testing.T) {
			denied := newAuthzSession(t, authzRole("no-"+string(r.perm), permissionsExcept(r.perm)...))
			requireForbidden(t, denied.call(r, denied.created.ID))
			none := newAuthzSession(t)
			requireForbidden(t, none.call(r, none.created.ID))
		})
	}
}

func TestSoftDeleteRoutesRequireCSRF(t *testing.T) {
	s := newAuthzSession(t, authzRole("deleter", rbac.ContentRestore, rbac.ContentPurge))
	for _, r := range softDeleteRoutes[:2] {
		response := s.do(r.method, "/api/v1/contents/"+s.created.ID+r.path[len("/api/v1/contents/{id}"):], "", s.cookie, nil)
		requireAuthTestError(t, response, http.StatusForbidden, "FORBIDDEN")
	}
}

func TestSoftDeleteFlow(t *testing.T) {
	s := newAuthzSession(t, authzRole("deleter", rbac.ContentDelete, rbac.ContentRestore, rbac.ContentPurge, rbac.ContentRead))
	id := s.created.ID
	undelete, purge, list := softDeleteRoutes[0], softDeleteRoutes[1], softDeleteRoutes[2]

	// Live entries can be neither undeleted nor purged.
	requireAuthTestStatus(t, s.call(undelete, id), http.StatusNotFound)
	requireAuthTestStatus(t, s.call(purge, id), http.StatusNotFound)
	requireAuthTestStatus(t, s.call(authzRoutes[4], id), http.StatusNoContent)

	response := s.call(list, "")
	requireAuthTestStatus(t, response, http.StatusOK)
	requireAuthTestNoStore(t, response)
	var listed struct {
		Data struct {
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &listed); err != nil || len(listed.Data.Items) != 1 || listed.Data.Items[0]["id"] != id || listed.Data.Items[0]["deleted_at"] == nil {
		t.Fatalf("deleted list %s", response.Body)
	}

	// The normal read hides it, undelete brings it back without deleted_at.
	requireAuthTestStatus(t, s.do(http.MethodGet, "/api/v1/contents/"+id, "", s.cookie, nil), http.StatusNotFound)
	response = s.call(undelete, id)
	requireAuthTestStatus(t, response, http.StatusOK)
	var restored struct{ Data map[string]any }
	if err := json.Unmarshal(response.Body.Bytes(), &restored); err != nil || restored.Data["id"] != id || restored.Data["status"] != "draft" {
		t.Fatalf("undelete %s", response.Body)
	}
	if _, leaked := restored.Data["deleted_at"]; leaked {
		t.Fatal("Content DTO must not expose deleted_at")
	}
	requireAuthTestStatus(t, s.do(http.MethodGet, "/api/v1/contents/"+id, "", s.cookie, nil), http.StatusOK)

	// Purge: 409 while media references it, then 204 and gone for good.
	requireAuthTestStatus(t, s.call(authzRoutes[4], id), http.StatusNoContent)
	s.repo.referenced = map[string]bool{id: true}
	requireAuthTestError(t, s.call(purge, id), http.StatusConflict, "CONFLICT")
	if len(s.repo.items) != 1 {
		t.Fatal("row removed despite media reference")
	}
	s.repo.referenced = nil
	requireAuthTestStatus(t, s.call(purge, id), http.StatusNoContent)
	requireAuthTestStatus(t, s.call(undelete, id), http.StatusNotFound)
	requireAuthTestStatus(t, s.call(purge, id), http.StatusNotFound)
}

func TestSoftDeleteIDAndPaginationValidation(t *testing.T) {
	s := newAuthzSession(t, authzRole("deleter", rbac.ContentRestore, rbac.ContentPurge))
	requireAuthTestError(t, s.call(softDeleteRoutes[0], authzMalformedID), http.StatusBadRequest, "VALIDATION_ERROR")
	requireAuthTestError(t, s.call(softDeleteRoutes[1], authzMalformedID), http.StatusBadRequest, "VALIDATION_ERROR")
	requireAuthTestError(t, s.do(http.MethodGet, "/api/v1/contents/deleted?page=0", "", s.cookie, nil), http.StatusBadRequest, "VALIDATION_ERROR")
	requireAuthTestError(t, s.do(http.MethodGet, "/api/v1/contents/deleted?per_page=x", "", s.cookie, nil), http.StatusBadRequest, "VALIDATION_ERROR")
}
