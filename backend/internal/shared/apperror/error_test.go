package apperror

import (
	"errors"
	"fmt"
	"testing"
)

func TestWrapping(t *testing.T) {
	cause := errors.New("private cause")
	appErr := New(Conflict, "Already exists", cause)
	wrapped := fmt.Errorf("service: %w", appErr)
	if !errors.Is(wrapped, cause) {
		t.Fatal("cause not discoverable with errors.Is")
	}
	var found *Error
	if !errors.As(wrapped, &found) || found != appErr {
		t.Fatal("application error not discoverable with errors.As")
	}
	if appErr.Error() != "conflict" {
		t.Fatal("Error must not expose cause or public message")
	}
}
