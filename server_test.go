package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

// newTestServer serves newHandler with a temporary history directory and a
// stand-in gateway.
func newTestServer(t *testing.T, gateway http.HandlerFunc) (*httptest.Server, store) {
	t.Helper()
	st := store{dir: t.TempDir()}
	srv := httptest.NewServer(newHandler(st, upstream(t, gateway), upstream(t, http.NotFound), embeddedPage()))
	t.Cleanup(srv.Close)
	return srv, st
}

// upstream starts a stand-in backend and returns its URL.
func upstream(t *testing.T, h http.HandlerFunc) *url.URL {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func do(t *testing.T, method, url, body string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(b)
}

func want(t *testing.T, res *http.Response, status int) {
	t.Helper()
	if res.StatusCode != status {
		t.Fatalf("%s %s: status = %d, want %d", res.Request.Method, res.Request.URL.Path, res.StatusCode, status)
	}
}

func TestChatAPI(t *testing.T) {
	srv, st := newTestServer(t, http.NotFound)
	one := srv.URL + "/api/chats/abc"

	res, body := do(t, "GET", srv.URL+"/api/chats", "")
	want(t, res, 200)
	if strings.TrimSpace(body) != "[]" {
		t.Errorf("empty list = %q, want []", body)
	}
	res, _ = do(t, "GET", one, "")
	want(t, res, 404)
	// The id in the path wins over the one in the body.
	res, _ = do(t, "PUT", one, `{"id":"other","title":"hello","messages":[{"role":"user","content":"hi"}]}`)
	want(t, res, 204)
	res, body = do(t, "GET", one, "")
	want(t, res, 200)
	if !strings.Contains(body, `"id":"abc"`) || !strings.Contains(body, `"content":"hi"`) {
		t.Errorf("chat = %s", body)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", res.Header.Get("Cache-Control"))
	}
	res, _ = do(t, "PUT", one+"/images/pic.png", "\x89PNG\r\n\x1a\nrest")
	want(t, res, 204)
	res, _ = do(t, "DELETE", one, "")
	want(t, res, 204)
	for _, p := range []string{st.path("abc"), st.imageDir("abc")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still exists after delete", p)
		}
	}
	res, _ = do(t, "DELETE", one, "")
	want(t, res, 204)
}

func TestChatAPIRejects(t *testing.T) {
	srv, _ := newTestServer(t, http.NotFound)
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/api/chats/UPPER", "", 400},
		{"GET", "/api/chats/a.b", "", 400},
		{"PUT", "/api/chats/abc", "{", 400},
		{"POST", "/api/chats/abc", "", 405},
		{"POST", "/api/chats", "", 405},
		{"PUT", "/api/chats/abc/images/pic.png", "not a png", 400},
		{"PUT", "/api/chats/abc/images/pic.jpg", "\x89PNG\r\n\x1a\n", 400},
		{"GET", "/api/chats/abc/images/PIC.png", "", 400},
		{"GET", "/api/chats/abc/images/none.png", "", 404},
	} {
		res, _ := do(t, c.method, srv.URL+c.path, c.body)
		if res.StatusCode != c.status {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, res.StatusCode, c.status)
		}
	}
}

func TestImageRoundTrip(t *testing.T) {
	srv, _ := newTestServer(t, http.NotFound)
	u := srv.URL + "/api/chats/abc/images/pic.png"
	png := "\x89PNG\r\n\x1a\nrest"
	res, _ := do(t, "PUT", u, png)
	want(t, res, 204)
	res, body := do(t, "GET", u, "")
	want(t, res, 200)
	if body != png || res.Header.Get("Content-Type") != "image/png" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("body %q, headers %v", body, res.Header)
	}
}

func TestGatewayProxy(t *testing.T) {
	srv, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		io.WriteString(w, r.Method+" "+r.URL.Path+" "+string(b))
	})
	res, body := do(t, "POST", srv.URL+"/v1/chat/completions", `{"x":1}`)
	want(t, res, 200)
	if body != `POST /v1/chat/completions {"x":1}` {
		t.Errorf("gateway saw %q", body)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", res.Header.Get("Cache-Control"))
	}
}

func TestEmbeddedPage(t *testing.T) {
	srv, _ := newTestServer(t, http.NotFound)
	res, body := do(t, "GET", srv.URL+"/", "")
	want(t, res, 200)
	if !strings.Contains(body, "<title>infergate chat</title>") {
		t.Error("/ does not serve the embedded page")
	}
}
