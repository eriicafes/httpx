package openapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eriicafes/httpx"
	"github.com/eriicafes/httpx/openapi/doc"
	"github.com/eriicafes/httpx/openapi/op"
)

func TestWithRouter_HandleFunc(t *testing.T) {
	base := http.NewServeMux()
	wrapped := WithRouter(base, "API", "0.0.0")

	wrapped.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("pong"))
	})

	req := httptest.NewRequest("GET", "/ping", nil)
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if rec.Body.String() != "pong" {
		t.Errorf("expected body 'pong', got %q", rec.Body.String())
	}
}

func TestWithRouter_Route(t *testing.T) {
	base := http.NewServeMux()
	wrapped := WithRouter(base, "API", "0.0.0")

	wrapped.Route("GET /hello", func(w http.ResponseWriter, r *http.Request) error {
		w.Write([]byte("hello"))
		return nil
	})

	req := httptest.NewRequest("GET", "/hello", nil)
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if rec.Body.String() != "hello" {
		t.Errorf("expected body 'hello', got %q", rec.Body.String())
	}
}

func TestWithRouter_DelegatesToInnerMux(t *testing.T) {
	base := http.NewServeMux()
	base.HandleFunc("GET /existing", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("from base"))
	})
	wrapped := WithRouter(base, "API", "0.0.0")

	req := httptest.NewRequest("GET", "/existing", nil)
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if rec.Body.String() != "from base" {
		t.Errorf("expected body 'from base', got %q", rec.Body.String())
	}
}

func TestWithRouter_Mux(t *testing.T) {
	base := http.NewServeMux()
	wrapped := WithRouter(base, "API", "0.0.0")
	wrapper2 := httpx.Use(wrapped)

	// UseRouter traverses the chain — verify the inner mux is accessible.
	r := UseRouter(wrapped)
	if r == nil {
		t.Fatal("expected UseRouter to extract Router from WithRouter mux")
	}
	r = UseRouter(wrapper2)
	if r == nil {
		t.Fatal("expected UseRouter to extract Router from WithRouter mux")
	}
}

func TestWithRouter_OpenapiDocOptions(t *testing.T) {
	base := http.NewServeMux()
	wrapped := WithRouter(base, "API", "0.0.0", doc.Version("3.1.1"))

	r := UseRouter(wrapped)
	if r == nil {
		t.Fatal("expected non-nil router")
	}
	d := r.GetDocument()
	if d.Info.Title != "API" {
		t.Errorf("expected title 'API', got %q", d.Info.Title)
	}
	if d.Info.Version != "0.0.0" {
		t.Errorf("expected version '0.0.0', got %q", d.Info.Version)
	}
	if d.Version != "3.1.1" {
		t.Errorf("expected openapi version '3.1.1', got %q", d.Version)
	}
}

// app embeds an httpx.Mux, as user structs that extend a mux do.
type app struct{ httpx.Mux }

func TestUseRouter_Lookup(t *testing.T) {
	errorHandler := func(w http.ResponseWriter, r *http.Request, err error) {
		w.WriteHeader(http.StatusTeapot)
	}
	tests := []struct {
		name string
		mux  func(inner httpx.Mux) httpx.ServeMux
		path string
	}{
		{"embedded", func(m httpx.Mux) httpx.ServeMux { return app{m} }, "/x"},
		{"embedded use", func(m httpx.Mux) httpx.ServeMux { return app{httpx.Use(m)} }, "/x"},
		{"embedded prefix", func(m httpx.Mux) httpx.ServeMux { return app{httpx.Prefix(m, "/api")} }, "/api/x"},
		{"embedded fallback", func(m httpx.Mux) httpx.ServeMux { return app{httpx.Fallback(m, errorHandler)} }, "/x"},
		{"prefix over embedded", func(m httpx.Mux) httpx.ServeMux { return httpx.Prefix(app{m}, "/api") }, "/api/x"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			inner := WithRouter(http.NewServeMux(), "API", "0.0.0")
			r := UseRouter(test.mux(inner))
			if r.doc != UseRouter(inner).doc {
				t.Fatal("expected: the WithRouter document, got: another document")
			}
			r.Operation("GET /x", op.Summary("x"))
			if _, ok := r.doc.Paths.PathItems.Get(test.path); !ok {
				t.Errorf("expected: path %q in document, got: missing", test.path)
			}
		})
	}

	t.Run("embedded without router", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("expected: panic, got: none")
			}
		}()
		UseRouter(app{httpx.Use(http.NewServeMux())})
	})

	t.Run("route handler", func(t *testing.T) {
		mux := WithRouter(httpx.Fallback(http.NewServeMux(), errorHandler), "API", "0.0.0")
		rec := httptest.NewRecorder()
		mux.RouteHandler(func(w http.ResponseWriter, r *http.Request) error {
			return http.ErrAbortHandler
		}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusTeapot {
			t.Errorf("expected: %d, got: %d", http.StatusTeapot, rec.Code)
		}
	})
}
