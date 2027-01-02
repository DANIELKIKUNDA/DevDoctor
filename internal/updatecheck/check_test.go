package updatecheck

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/publisher"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.10.0", "1.9.9", true}, {"v1.2.1", "1.2.0", true}, {"1.2.0", "1.2.0", false}, {"1.1.9", "1.2.0", false}, {"2.0", "1.0.0", false}, {"1.3.0-rc1", "1.2.0", false}, {"", "1.0.0", false}} {
		if Newer(c.a, c.b) != c.want {
			t.Error(c)
		}
	}
}

func TestAsk(t *testing.T) {
	code, body := 200, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" || r.Method != "GET" || r.Header.Get("Cookie") != "" {
			t.Error("more than a question was sent")
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	old := api
	api = server.URL
	defer func() { api = old }()
	body = `{"tag_name":"v1.3.0","html_url":"https://evil.example/x"}`
	if a, err := Ask(context.Background(), "1.2.0"); err != nil || !a.Newer || a.Latest != "1.3.0" || a.Page != "https://github.com/"+publisher.Downloads+"/releases/latest" {
		t.Fatal(a, err)
	}
	code = 404
	if a, err := Ask(context.Background(), "1.2.0"); err != nil || a.Newer || a.Latest != "" {
		t.Fatal(a, err)
	}
	for _, c := range []struct {
		code int
		body string
	}{{500, ""}, {403, ""}, {200, "x"}, {200, `{"tag_name":"<b>"}`}} {
		code, body = c.code, c.body
		if _, err := Ask(context.Background(), "1.2.0"); !errors.Is(err, ErrOffline) {
			t.Error(c, err)
		}
	}
}
