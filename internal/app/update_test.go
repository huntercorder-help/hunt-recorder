package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdate(t *testing.T) {
	for in, want := range map[string]string{"": "", "me/hunt": "me/hunt", " https://github.com/me/hunt.git ": "me/hunt", "github.com/me/hunt/releases": "me/hunt"} {
		if got, err := CleanRepo(in); err != nil || got != want {
			t.Errorf("%q -> %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"hunt", "me/../x", "https://evil.example/a/b", "a b/c"} {
		if got, err := CleanRepo(bad); err == nil {
			t.Errorf("%q accepted as %q", bad, got)
		}
	}
	tag, code := "v99.0.0", 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
		w.Write([]byte(`{"tag_name":"` + tag + `","html_url":"https://evil.example"}`))
	}))
	defer srv.Close()
	releaseAPI = srv.URL + "/"
	if u := lookUp(context.Background(), "me/hunt", false); u.Version != "99.0.0" || u.URL != "https://github.com/me/hunt/releases" {
		t.Errorf("%+v", u)
	}
	tag = "v" + Version
	if u := lookUp(context.Background(), "me/hunt", false); u.Version != "" || !u.Checked {
		t.Errorf("same version offered: %+v", u)
	}
	findTool = func() string { return "" }
	if code = 404; lookUp(context.Background(), "me/hunt", false).Error == "" {
		t.Error("missing release not reported")
	}
	if !newer("1.10.0", "1.9.9") || newer("1.0", "1.0.0") {
		t.Error("versions compared wrongly")
	}
}
