package contenthttp

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

type mediaResponse struct {
	Media []content.MediaReference `json:"media"`
}

func (h *Handler) getMedia(c *gin.Context) {
	refs, err := h.service.GetMedia(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, mediaResponse{refs})
}
func (h *Handler) putMedia(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input struct {
		Media json.RawMessage `json:"media"`
	}
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	if len(input.Media) == 0 || string(input.Media) == "null" {
		httpapi.Fail(c, validation(apperror.FieldError{Field: "media", Code: "required"}))
		return
	}
	var raw []struct {
		MediaID  string `json:"media_id"`
		Role     string `json:"role"`
		Position *int   `json:"position"`
	}
	if err := json.Unmarshal(input.Media, &raw); err != nil {
		httpapi.Fail(c, validation(apperror.FieldError{Field: "media", Code: "type"}))
		return
	}
	refs := make([]content.MediaReference, 0, len(raw))
	for _, r := range raw {
		if r.Position == nil {
			httpapi.Fail(c, validation(apperror.FieldError{Field: "position", Code: "required"}))
			return
		}
		refs = append(refs, content.MediaReference{MediaID: r.MediaID, Role: r.Role, Position: *r.Position})
	}
	refs, err := h.service.ReplaceMedia(c.Request.Context(), c.Param("id"), refs)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, mediaResponse{refs})
}
