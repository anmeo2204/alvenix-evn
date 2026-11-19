package content

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"golang-core/backend/internal/shared/apperror"
)

func TestEmbeddedMedia(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       []string
		bad        bool
	}{
		{"dedupe", "<img src=\"media://" + strings.ToUpper(testID) + "\"> [a](media://" + testID + ")", []string{testID}, false},
		{"external", "https://example.com/a.png", []string{}, false},
		{"external managed path", "https://example.test/media://00000000-0000-4000-8000-000000000001", []string{}, false},
		{"external malformed path", "https://example.test/media://bad", []string{}, false},
		{"external query", "https://example.test/?ref=media://" + testID, []string{}, false},
		{"external and standalone", "https://example.test/media://bad media://" + testID, []string{testID}, false},
		{"empty", "media://", nil, true},
		{"invalid", "media://bad", nil, true},
		{"suffix", "media://" + testID + "oops", nil, true},
		{"mixed", "media://" + testID + " media://bad", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := EmbeddedMedia(tc.body)
			if (err != nil) != tc.bad || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}
func TestNormalizeMedia(t *testing.T) {
	id2 := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	refs := []MediaReference{{testID, "attachment", 0}, {testID, "gallery", 8}, {id2, "gallery", 2}, {testID, "featured", 0}}
	got, err := NormalizeMedia(refs)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Role != "featured" || got[1].MediaID != id2 || got[2].Position != 8 || got[3].Role != "attachment" {
		t.Fatalf("order %v", got)
	}
	for _, tc := range []struct {
		name string
		refs []MediaReference
	}{
		{"two featured", []MediaReference{{testID, "featured", 0}, {id2, "featured", 1}}},
		{"same role id", []MediaReference{{testID, "gallery", 0}, {testID, "gallery", 1}}},
		{"same position", []MediaReference{{testID, "gallery", 0}, {id2, "gallery", 0}}},
		{"uuid", []MediaReference{{"bad", "gallery", 0}}},
		{"role", []MediaReference{{testID, "embedded", 0}}},
		{"position", []MediaReference{{testID, "gallery", -1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NormalizeMedia(tc.refs); err == nil {
				t.Fatal("accepted invalid refs")
			}
		})
	}
}
func TestMalformedTokensDoNotWrite(t *testing.T) {
	repo := &memoryRepo{}
	svc := NewService(repo)
	if _, err := svc.Create(context.Background(), CreateInput{Title: "a", Slug: "a", Body: "media://bad"}); err == nil {
		t.Fatal("accepted")
	}
	body := "media://bad"
	if _, err := svc.Update(context.Background(), testID, UpdateInput{Body: &body}); err == nil {
		t.Fatal("accepted")
	}
	if len(repo.created) != 0 || len(repo.updates) != 0 {
		t.Fatal("repository called")
	}
}
func TestMediaErrorTranslation(t *testing.T) {
	for _, err := range []error{ErrMediaNotFound, ErrMediaUnavailable} {
		got := translate("write", err)
		var app *apperror.Error
		if !errors.As(got, &app) || !errors.Is(got, err) {
			t.Fatalf("translation %v", got)
		}
		want := apperror.Validation
		if err == ErrMediaUnavailable {
			want = apperror.Conflict
		}
		if app.Kind != want {
			t.Fatalf("got %v", app)
		}
	}
}
