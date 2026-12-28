package content

import (
	"context"
	"testing"
)

func TestSanitizeBody(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"empty":       {"", ""},
		"plain":       {"hello", "hello"},
		"editor html": {`<p style="text-align: center">a <strong>b</strong></p>`, `<p style="text-align: center">a <strong>b</strong></p>`},
		"script":      {`<p>x</p><script>alert(1)</script>`, `<p>x</p>`},
		"onerror":     {`<p onclick="x()">hi</p>`, `<p>hi</p>`},
		"js href":     {`<a href="javascript:alert(1)">x</a>`, `x`},
		"iframe":      {`<iframe src="https://e.com"></iframe>ok`, `ok`},
		"bad style":   {`<p style="position:fixed">x</p>`, `<p>x</p>`},
		"https link":  {`<a href="https://e.com">x</a>`, `<a href="https://e.com" rel="noreferrer">x</a>`},
		"broken html": {`<p><strong>x`, `<p><strong>x`},
		"media link":  {`<a href="media://123e4567-e89b-42d3-a456-426614174000">f</a>`, `<a href="media://123e4567-e89b-42d3-a456-426614174000" rel="noreferrer">f</a>`},
	}
	for name, c := range cases {
		if got := sanitizeBody(c.in); got != c.want {
			t.Errorf("%s: got %q want %q", name, got, c.want)
		}
	}
}

func TestServiceSanitizesBodyOnWrite(t *testing.T) {
	const dirty, clean = `<p>hi</p><script>x()</script>`, `<p>hi</p>`
	svc := NewService(&memoryRepo{})
	got, err := svc.Create(context.Background(), CreateInput{Title: "t", Slug: "a", Body: dirty})
	if err != nil || got.Body != clean {
		t.Fatalf("create: %q %v", got.Body, err)
	}
	got, err = svc.Update(context.Background(), testID, UpdateInput{Body: ptr(dirty)})
	if err != nil || got.Body != clean {
		t.Fatalf("update: %q %v", got.Body, err)
	}
}
