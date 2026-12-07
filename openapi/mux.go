package openapi

import (
	"net/http"

	"github.com/eriicafes/httpx"
	"github.com/eriicafes/httpx/openapi/doc"
)

// WithRouter wraps mux with an embedded OpenAPI Router configured by opts.
// Use UseRouter to retrieve the Router and register OpenAPI operations and route handlers.
func WithRouter(mux httpx.ServeMux, title, version string, opts ...doc.Option) httpx.Mux {
	return &openapiMux{mux, NewRouter(title, version, opts...)}
}

// routerKey is the key WithRouter answers with its Router.
type routerKey struct{}

type openapiMux struct {
	mux    httpx.ServeMux
	router *Router
}

var _ httpx.Mux = (*openapiMux)(nil)

func (m *openapiMux) Unwrap() httpx.ServeMux {
	return m.mux
}

func (m *openapiMux) Lookup(key any) any {
	if key == (routerKey{}) {
		return m.router
	}
	return httpx.MuxLookup(m.mux, key)
}

func (m *openapiMux) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mux.ServeHTTP(w, r)
}

func (m *openapiMux) Handle(pattern string, handler http.Handler) {
	m.mux.Handle(pattern, handler)
}

func (m *openapiMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, http.HandlerFunc(handler))
}

func (m *openapiMux) Route(pattern string, handler func(http.ResponseWriter, *http.Request) error) {
	m.Handle(pattern, httpx.Handler(m, handler))
}

func (m *openapiMux) RouteHandler(handler func(http.ResponseWriter, *http.Request) error) http.Handler {
	return httpx.Handler(m, handler)
}
