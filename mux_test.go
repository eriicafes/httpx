package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eriicafes/httpx/httperrors"
)

var handlerTests = []struct {
	name           string
	handler        func(http.ResponseWriter, *http.Request) error
	expectedStatus int
	expectedError  string
	expectedBody   string
	expectedCode   string
}{
	{
		name: "success",
		handler: func(w http.ResponseWriter, r *http.Request) error {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("success"))
			return nil
		},
		expectedStatus: http.StatusOK,
		expectedBody:   "success",
	},
	{
		name: "with error",
		handler: func(w http.ResponseWriter, r *http.Request) error {
			return errors.New("test error")
		},
		expectedStatus: http.StatusBadRequest,
		expectedError:  "test error",
	},
	{
		name: "with HTTP error",
		handler: func(w http.ResponseWriter, r *http.Request) error {
			return httperrors.New("forbidden", http.StatusForbidden)
		},
		expectedStatus: http.StatusForbidden,
		expectedError:  "forbidden",
	},
	{
		name: "with HTTP error with code",
		handler: func(w http.ResponseWriter, r *http.Request) error {
			return httperrors.New("validation failed", http.StatusUnprocessableEntity, httperrors.Code("VALIDATION_ERROR"))
		},
		expectedStatus: http.StatusUnprocessableEntity,
		expectedError:  "validation failed",
		expectedCode:   "VALIDATION_ERROR",
	},
	{
		name: "with internal error",
		handler: func(w http.ResponseWriter, r *http.Request) error {
			dbErr := errors.New("database connection failed")
			return InternalError(dbErr, "Failed to fetch user")
		},
		expectedStatus: http.StatusInternalServerError,
		expectedError:  "Failed to fetch user",
	},
	{
		name: "error handler clears content-length header",
		handler: func(w http.ResponseWriter, r *http.Request) error {
			w.Header().Set("Content-Length", "12345")
			w.Header().Set("X-Custom-Header", "should-remain")
			return errors.New("test error")
		},
		expectedStatus: http.StatusBadRequest,
		expectedError:  "test error",
	},
}

func TestHandlerFunc(t *testing.T) {
	tests := handlerTests

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := HandlerFunc(tt.handler)

			req := httptest.NewRequest("GET", "/test", nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, rec.Code)
			}

			if tt.expectedBody != "" {
				if rec.Body.String() != tt.expectedBody {
					t.Errorf("expected body %q, got %q", tt.expectedBody, rec.Body.String())
				}
				return
			}

			// Verify error handler sets correct headers
			if rec.Header().Get("Content-Length") != "" {
				t.Errorf("expected Content-Length to be cleared, got %q", rec.Header().Get("Content-Length"))
			}

			if rec.Header().Get("Content-Type") != "application/json" {
				t.Errorf("expected Content-Type 'application/json', got %q", rec.Header().Get("Content-Type"))
			}

			if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("expected X-Content-Type-Options 'nosniff', got %q", rec.Header().Get("X-Content-Type-Options"))
			}

			if tt.expectedError != "" {
				var response map[string]any
				if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}

				if response["error"] != tt.expectedError {
					t.Errorf("expected error message %q, got %q", tt.expectedError, response["error"])
				}

				if tt.expectedCode != "" {
					if response["code"] != tt.expectedCode {
						t.Errorf("expected code %q, got %q", tt.expectedCode, response["code"])
					}
				}
			}
		})
	}
}

func TestMux_Route(t *testing.T) {
	tests := handlerTests

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux := New()
			mux.Route("GET /test", tt.handler)

			req := httptest.NewRequest("GET", "/test", nil)
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, rec.Code)
			}

			if tt.expectedBody != "" {
				if rec.Body.String() != tt.expectedBody {
					t.Errorf("expected body %q, got %q", tt.expectedBody, rec.Body.String())
				}
				return
			}

			// Verify error handler sets correct headers
			if rec.Header().Get("Content-Length") != "" {
				t.Errorf("expected Content-Length to be cleared, got %q", rec.Header().Get("Content-Length"))
			}

			if rec.Header().Get("Content-Type") != "application/json" {
				t.Errorf("expected Content-Type 'application/json', got %q", rec.Header().Get("Content-Type"))
			}

			if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("expected X-Content-Type-Options 'nosniff', got %q", rec.Header().Get("X-Content-Type-Options"))
			}

			if tt.expectedError != "" {
				var response map[string]any
				if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}

				if response["error"] != tt.expectedError {
					t.Errorf("expected error message %q, got %q", tt.expectedError, response["error"])
				}

				if tt.expectedCode != "" {
					if response["code"] != tt.expectedCode {
						t.Errorf("expected code %q, got %q", tt.expectedCode, response["code"])
					}
				}
			}
		})
	}
}

func TestInternalError(t *testing.T) {
	tests := []struct {
		name            string
		underlyingError error
		message         string
		expectedMessage string
	}{
		{
			name:            "empty message uses default",
			underlyingError: errors.New("underlying error"),
			message:         "",
			expectedMessage: "Something went wrong",
		},
		{
			name:            "custom message",
			underlyingError: errors.New("database error"),
			message:         "Failed to save",
			expectedMessage: "Failed to save",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := InternalError(tt.underlyingError, tt.message)

			if err.Error() != tt.expectedMessage {
				t.Errorf("expected message %q, got %q", tt.expectedMessage, err.Error())
			}

			unwrapped := errors.Unwrap(err)
			if unwrapped != tt.underlyingError {
				t.Errorf("expected unwrapped error to be %v, got %v", tt.underlyingError, unwrapped)
			}
		})
	}
}

func TestMuxErrorHandler(t *testing.T) {
	mux := Fallback(http.NewServeMux(), func(w http.ResponseWriter, r *http.Request, err error) {
		w.WriteHeader(http.StatusTeapot)
		w.Write([]byte("custom error"))
	})
	handler := MuxErrorHandler(mux)

	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()

	handler.HandleError(rec, req, errors.New("test error"))

	if rec.Code != http.StatusTeapot {
		t.Errorf("expected status %d, got %d", http.StatusTeapot, rec.Code)
	}

	if rec.Body.String() != "custom error" {
		t.Errorf("expected body 'custom error', got %q", rec.Body.String())
	}
}

func TestHandler(t *testing.T) {
	handler := Handler(http.NewServeMux(), func(w http.ResponseWriter, r *http.Request) error {
		return errors.New("handler error")
	})

	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}

	// Verify it used the mux's error handler
	var response map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if response["error"] != "handler error" {
		t.Errorf("expected error message 'handler error', got %q", response["error"])
	}
}

// app embeds a Mux, as user structs that extend a mux do.
type app struct{ Mux }

// statusHandler returns an error handler that replies with status.
func statusHandler(status int) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		w.WriteHeader(status)
	}
}

func failing(w http.ResponseWriter, r *http.Request) error {
	return errors.New("failed")
}

// serveStatus serves a GET / request with h and returns the response status.
func serveStatus(h http.Handler) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec.Code
}

func TestMuxErrorHandler_Lookup(t *testing.T) {
	tests := []struct {
		name     string
		mux      ServeMux
		expected int
	}{
		{"plain mux", http.NewServeMux(), http.StatusBadRequest},
		{"fallback", Fallback(http.NewServeMux(), statusHandler(http.StatusTeapot)), http.StatusTeapot},
		{"embedded fallback", app{Fallback(http.NewServeMux(), statusHandler(http.StatusTeapot))}, http.StatusTeapot},
		{"embedded use over fallback", app{Use(Fallback(http.NewServeMux(), statusHandler(http.StatusTeapot)))}, http.StatusTeapot},
		{"embedded prefix over fallback", app{Prefix(Fallback(http.NewServeMux(), statusHandler(http.StatusTeapot)), "/x")}, http.StatusTeapot},
		{"embedded normalize over fallback", app{NormalizeTrailingSlash(Fallback(http.NewServeMux(), statusHandler(http.StatusTeapot)))}, http.StatusTeapot},
		{"fallback over embedded fallback", Fallback(app{Fallback(http.NewServeMux(), statusHandler(http.StatusTeapot))}, statusHandler(http.StatusConflict)), http.StatusConflict},
		{"nearest fallback wins", Use(Fallback(Fallback(http.NewServeMux(), statusHandler(http.StatusTeapot)), statusHandler(http.StatusConflict))), http.StatusConflict},
		{"embedded without fallback", app{Use(http.NewServeMux())}, http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := serveStatus(Handler(test.mux, failing)); got != test.expected {
				t.Errorf("expected: %d, got: %d", test.expected, got)
			}
		})
	}
}

func TestMuxPrefix_Lookup(t *testing.T) {
	tests := []struct {
		name     string
		mux      ServeMux
		expected string
	}{
		{"embedded prefix", app{Prefix(http.NewServeMux(), "/api")}, "/api"},
		{"embedded nested prefix", app{Prefix(Prefix(http.NewServeMux(), "/v1"), "/api")}, "/v1/api"},
		{"prefix over embedded prefix", Prefix(app{Prefix(http.NewServeMux(), "/v1")}, "/api"), "/v1/api"},
		{"embedded use over prefix", app{Use(Prefix(http.NewServeMux(), "/api"))}, "/api"},
		{"embedded without prefix", app{Use(http.NewServeMux())}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := MuxPrefix(test.mux); got != test.expected {
				t.Errorf("expected: %q, got: %q", test.expected, got)
			}
		})
	}
}

type unknownKey struct{}

func TestMuxLookup(t *testing.T) {
	tests := []struct {
		name string
		mux  ServeMux
		key  any
	}{
		{"plain mux", http.NewServeMux(), errorHandlerKey{}},
		{"nil mux", nil, prefixKey{}},
		{"unknown key", Fallback(Prefix(http.NewServeMux(), "/x"), statusHandler(http.StatusTeapot)), unknownKey{}},
		{"key not in chain", Use(NormalizeTrailingSlash(http.NewServeMux())), errorHandlerKey{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := MuxLookup(test.mux, test.key); got != nil {
				t.Errorf("expected: nil, got: %v", got)
			}
		})
	}
}

func TestRouteHandler(t *testing.T) {
	var calls int
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			next.ServeHTTP(w, r)
		})
	}
	fallback := func() ServeMux { return Fallback(http.NewServeMux(), statusHandler(http.StatusTeapot)) }
	tests := []struct {
		name string
		mux  Mux
	}{
		{"fallback", Fallback(http.NewServeMux(), statusHandler(http.StatusTeapot))},
		{"use", Use(fallback(), mw)},
		{"prefix", Prefix(fallback(), "/x")},
		{"normalize", NormalizeTrailingSlash(fallback())},
		{"embedded", app{Use(fallback(), mw)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls = 0
			if got := serveStatus(test.mux.RouteHandler(failing)); got != http.StatusTeapot {
				t.Errorf("expected: %d, got: %d", http.StatusTeapot, got)
			}
			if got, want := serveStatus(test.mux.RouteHandler(failing)), serveStatus(Handler(test.mux, failing)); got != want {
				t.Errorf("expected: %d like Handler, got: %d", want, got)
			}
			if calls != 0 {
				t.Errorf("expected: middleware not run, got: %d calls", calls)
			}
		})
	}

	t.Run("route applies middleware once", func(t *testing.T) {
		calls = 0
		mux := Use(fallback(), mw)
		mux.Route("GET /", failing)
		if got := serveStatus(mux); got != http.StatusTeapot {
			t.Errorf("expected: %d, got: %d", http.StatusTeapot, got)
		}
		if calls != 1 {
			t.Errorf("expected: 1 middleware call, got: %d", calls)
		}
	})
}
