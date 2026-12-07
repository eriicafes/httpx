package httpx

import "net/http"

// Fallback returns a Mux which executes errorHandler when the handler returns a non-nil error.
func Fallback(mux ServeMux, errorHandler func(http.ResponseWriter, *http.Request, error)) Mux {
	return &fallbackMux{mux, errorHandler}
}

type fallbackMux struct {
	mux          ServeMux
	errorHandler func(http.ResponseWriter, *http.Request, error)
}

var _ Mux = (*fallbackMux)(nil)

func (m *fallbackMux) Unwrap() ServeMux {
	return m.mux
}

func (m *fallbackMux) Lookup(key any) any {
	if key == (errorHandlerKey{}) {
		return errorHandlerFunc(m.errorHandler)
	}
	return MuxLookup(m.mux, key)
}

func (m *fallbackMux) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mux.ServeHTTP(w, r)
}

func (m *fallbackMux) Handle(pattern string, handler http.Handler) {
	m.mux.Handle(pattern, handler)
}

func (m *fallbackMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, http.HandlerFunc(handler))
}

func (m *fallbackMux) Route(pattern string, handler func(http.ResponseWriter, *http.Request) error) {
	m.Handle(pattern, Handler(m, handler))
}

func (m *fallbackMux) RouteHandler(handler func(http.ResponseWriter, *http.Request) error) http.Handler {
	return Handler(m, handler)
}
