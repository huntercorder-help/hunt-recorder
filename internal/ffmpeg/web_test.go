package ffmpeg

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A download that starts encrypted must stay so.
func TestNoPlainRedirect(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("x")) }))
	defer plain.Close()
	safe := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, plain.URL, http.StatusFound) }))
	defer safe.Close()
	c := safe.Client()
	c.CheckRedirect = Web.CheckRedirect
	if r, err := c.Get(safe.URL); err == nil {
		r.Body.Close()
		t.Error("it went on without encryption")
	}
}
