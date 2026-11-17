// Package taxonomyhttp is the Gin adapter of the taxonomy module.
package taxonomyhttp

import (
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/taxonomy"
	"golang-core/backend/internal/shared/apperror"
)

const maxBodyBytes = 1 << 20

// noStore marks every taxonomy response as uncacheable. It runs before auth
// and csrf so their 401 and 403 responses carry the header too.
func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}

type pagination struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

// parsePageQuery fills defaults for absent page and per_page and parses the
// integers. Range rules belong to the service. Unknown parameters are ignored.
func parsePageQuery(q url.Values) (page, perPage int, err error) {
	page, perPage = taxonomy.DefaultPage, taxonomy.DefaultPerPage
	var fields []apperror.FieldError
	number := func(name string, dst *int) {
		if !q.Has(name) {
			return
		}
		n, convErr := strconv.Atoi(q.Get(name))
		if convErr != nil {
			fields = append(fields, apperror.FieldError{Field: name, Code: "type"})
			return
		}
		*dst = n
	}
	number("page", &page)
	number("per_page", &perPage)
	if len(fields) > 0 {
		return 0, 0, validation(fields)
	}
	return page, perPage, nil
}

func validation(fields []apperror.FieldError) *apperror.Error {
	err := apperror.New(apperror.Validation, "", nil)
	err.Fields = fields
	return err
}

// optionalString returns nil for an absent key and the decoded string
// otherwise. JSON null records code "required" and a non-string value code
// "type", both against the field name; the value is never echoed.
func optionalString(name string, raw json.RawMessage, fields *[]apperror.FieldError) *string {
	if raw == nil {
		return nil
	}
	if string(raw) == "null" {
		*fields = append(*fields, apperror.FieldError{Field: name, Code: "required"})
		return nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		*fields = append(*fields, apperror.FieldError{Field: name, Code: "type"})
		return nil
	}
	return &value
}
