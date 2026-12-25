package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTestVersions(t *testing.T) {
	latest := `{"tag_name":"v98.0.0","assets":[]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/latest") {
			w.Write([]byte(latest))
			return
		}
		w.Write([]byte(`[{"tag_name":"v99.5.0","draft":true},{"tag_name":"v97.0.0"},{"tag_name":"v99.0.0","prerelease":true,"assets":[{"id":3,"name":"HuntRecorder.zip","size":1,"state":"uploaded","digest":"sha256:aa"}]},` + latest + `]`))
	}))
	defer srv.Close()
	defer func(s string) { releaseAPI = s }(releaseAPI)
	releaseAPI = srv.URL + "/"
	if u := lookUp(context.Background(), "me/hunt", false); u.Version != "98.0.0" || u.Test {
		t.Errorf("usual: %+v", u)
	}
	if u := lookUp(context.Background(), "me/hunt", true); u.Version != "99.0.0" || !u.Test || u.file != 3 {
		t.Errorf("with test versions: %+v", u)
	}
}
