package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"golang-core/backend/internal/shared/apperror"
)

// BindJSON accepts exactly one non-null JSON value and uses Gin's existing
// binding validator. It never writes a response or exposes raw decoder errors.
func BindJSON(c *gin.Context, dst any) error {
	decoder := json.NewDecoder(c.Request.Body)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return invalidJSON(err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		return invalidJSON(err)
	}
	if string(raw) == "null" {
		return invalidJSON(nil)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		result := invalidJSON(err)
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			result.Fields = []apperror.FieldError{{Field: typeErr.Field, Code: "type"}}
		}
		return result
	}
	if err := binding.Validator.ValidateStruct(dst); err != nil {
		var fields validator.ValidationErrors
		if !errors.As(err, &fields) {
			return apperror.New(apperror.Internal, "", err)
		}
		result := apperror.New(apperror.Validation, "", err)
		for _, field := range fields {
			if name := jsonFieldPath(reflect.TypeOf(dst), field.StructNamespace()); name != "" {
				result.Fields = append(result.Fields, apperror.FieldError{Field: name, Code: field.Tag()})
			}
		}
		return result
	}
	return nil
}

func invalidJSON(cause error) *apperror.Error {
	return apperror.New(apperror.Validation, "Invalid JSON request", cause)
}

// Resolve JSON tags without changing the global validator. Collection indexes
// and map keys are omitted, so rejected map keys can never leak into responses.
func jsonFieldPath(t reflect.Type, namespace string) string {
	parts := strings.Split(namespace, ".")
	var names []string
	for _, part := range parts[1:] {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct {
			return ""
		}
		name, _, _ := strings.Cut(part, "[")
		field, ok := t.FieldByName(name)
		if !ok {
			return ""
		}
		tag := strings.Split(field.Tag.Get("json"), ",")[0]
		if tag == "-" {
			return ""
		}
		if tag == "" && !field.Anonymous {
			tag = field.Name
		}
		if tag != "" {
			names = append(names, tag)
		}
		t = field.Type
	}
	return strings.Join(names, ".")
}
