// Package httpx provides extended HTTP utilities for Go, extending net/http
// with error-returning handlers, middleware support, graceful shutdown, and
// composable mux wrappers.
//
// # Error-Returning Handlers
//
// The core feature is handlers that return errors instead of manually writing
// error responses:
//
//	mux := httpx.New()
//	mux.Route("GET /users/{id}", func(w http.ResponseWriter, r *http.Request) error {
//	    user, err := getUser(r.PathValue("id"))
//	    if err != nil {
//	        return httpx.InternalError(err, "Failed to retrieve user")
//	    }
//	    return httpx.Send(w, user)
//	})
//
// Errors are automatically converted to JSON responses with appropriate status codes:
//   - Regular errors: 400 Bad Request
//   - Internal errors (httpx.InternalError): 500 Internal Server Error (logged server-side)
//   - HTTP errors (httperrors.HTTPError): Custom status codes and details
//
// # Graceful Shutdown
//
// The ListenAndServe function provides automatic graceful shutdown on SIGINT/SIGTERM:
//
//	httpx.ListenAndServe(":8080", mux, &httpx.ServerConfig{
//	    ShutdownTimeout: 30 * time.Second,
//	})
//
// # Middleware
//
// Apply middleware to routes using the Use wrapper:
//
//	mux := httpx.Use(
//	    http.NewServeMux(),
//	    loggingMiddleware,
//	    authMiddleware,
//	)
//
// # Composable Mux Wrappers
//
// Chain multiple mux wrappers for layered functionality:
//
//	mux := httpx.New()
//	mux = httpx.NormalizeTrailingSlash(mux)
//	mux = httpx.Prefix(mux, "/api/v1")
//	mux = httpx.Use(mux, corsMiddleware)
//	mux = httpx.Fallback(mux, customErrorHandler)
//
// Available mux wrappers:
//   - Prefix: Add common prefix to routes
//   - Use: Apply middleware
//   - Fallback: Custom error handling
//   - NormalizeTrailingSlash: Handle routes with/without trailing slashes
//
// # Request and Response Helpers
//
// Simplified JSON encoding and decoding:
//
//	// Read request body
//	user, err := httpx.Read[User](r)
//
//	// Send response
//	httpx.Send(w, user)
//	httpx.SendStatus(w, http.StatusCreated, user)
//
// # Subpackages
//
// The httpx module includes specialized subpackages:
//
//   - httperrors: Structured HTTP error handling with status codes
//   - contextkey: Type-safe context key management
//   - session: Session-based authentication with cookies and flash messages
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/eriicafes/httpx/httperrors"
)

// ServeMux is the generic interface for route registering mux.
type ServeMux interface {
	http.Handler
	Handle(pattern string, handler http.Handler)
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

// Mux is a specialized mux that can register routes with handlers that return an error.
//
// Muxes wrap each other to add behavior, such as [Prefix], [Use] and [Fallback],
// and a struct that embeds a Mux is a Mux too. Wrap the mux before registering
// routes, since routes registered earlier are not affected by later wrappers.
type Mux interface {
	ServeMux

	// Unwrap returns the mux this mux wraps.
	Unwrap() ServeMux

	// Lookup returns the value the mux chain holds for key, or nil.
	// A mux answers the keys it owns and passes other keys to the mux it wraps
	// with [MuxLookup]. It must never pass its receiver to MuxLookup.
	Lookup(key any) any

	// Route registers handler for pattern. A non-nil error returned by handler
	// is handled with the mux chain's error handler.
	Route(pattern string, handler func(http.ResponseWriter, *http.Request) error)

	// RouteHandler returns a handler that calls handler and handles a non-nil
	// error with the mux chain's error handler.
	RouteHandler(handler func(http.ResponseWriter, *http.Request) error) http.Handler
}

func New() Mux {
	return Use(http.NewServeMux())
}

// HandlerFunc allows the use of handler functions that return an error
// as HTTP handlers. HandlerFunc(f) is a [http.Handler] that calls f.
// If returned error is non-nil, it handles the error using the default error handler.
//
// The default error handler replies to the request with a JSON response
// of the error message and status code based on error type:
//   - Regular errors: [http.StatusBadRequest] (400)
//   - Internal errors ([InternalError]): [http.StatusInternalServerError] (500)
//   - HTTP errors ([httperrors.HTTPError]): Custom status codes and details
type HandlerFunc func(http.ResponseWriter, *http.Request) error

func (f HandlerFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := f(w, r); err != nil {
		defaultErrorHandler(w, r, err)
	}
}

type ErrorHandler interface {
	HandleError(http.ResponseWriter, *http.Request, error)
}

// Handler converts a handler function that returns an error into an [http.Handler].
// Handler(mux, f) is a [http.Handler] that calls f.
// If returned error is non-nil, it handles the error using the error handler
// extracted from mux. If mux is nil, the default error handler is used.
//
// The default error handler replies to the request with a JSON response
// of the error message and status code based on error type:
//   - Regular errors: [http.StatusBadRequest] (400)
//   - Internal errors ([InternalError]): [http.StatusInternalServerError] (500)
//   - HTTP errors ([httperrors.HTTPError]): Custom status codes and details
func Handler(mux ServeMux, handler func(http.ResponseWriter, *http.Request) error) http.Handler {
	errorHandler := MuxErrorHandler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := handler(w, r); err != nil {
			errorHandler.HandleError(w, r, err)
		}
	})
}

// MuxLookup returns the value mux holds for key, or nil when mux is not a Mux
// or no mux in its chain holds key.
func MuxLookup(mux ServeMux, key any) any {
	if m, ok := mux.(Mux); ok {
		return m.Lookup(key)
	}
	return nil
}

// MuxErrorHandler returns the error handler of the nearest [Fallback] in the
// mux chain. If there is none, the default error handler is returned.
//
// The default error handler replies to the request with a JSON response
// of the error message and status code based on error type:
//   - Regular errors: [http.StatusBadRequest] (400)
//   - Internal errors ([InternalError]): [http.StatusInternalServerError] (500)
//   - HTTP errors ([httperrors.HTTPError]): Custom status codes and details
func MuxErrorHandler(mux ServeMux) ErrorHandler {
	if h, ok := MuxLookup(mux, errorHandlerKey{}).(ErrorHandler); ok {
		return h
	}
	return errorHandlerFunc(defaultErrorHandler)
}

// errorHandlerKey is the key Fallback answers with its error handler.
type errorHandlerKey struct{}

type errorHandlerFunc func(http.ResponseWriter, *http.Request, error)

func (f errorHandlerFunc) HandleError(w http.ResponseWriter, r *http.Request, err error) {
	f(w, r, err)
}

// defaultErrorHandler is the default error handler used by [HandlerFunc] and [Handler].
// It handles errors returned from handlers and sends appropriate HTTP responses.
//
// Error handling behavior:
//   - Regular errors: [http.StatusBadRequest] (400)
//   - Internal errors ([InternalError]): [http.StatusInternalServerError] (500)
//   - HTTP errors ([httperrors.HTTPError]): Custom status codes and details
//
// All responses are JSON-encoded with Content-Type set to "application/json".
// For internal errors, the underlying error is logged to help with debugging and
// only the user-friendly message is sent to the client.
func defaultErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	h := w.Header()
	h.Del("Content-Length")
	h.Set("Content-Type", "application/json")
	h.Set("X-Content-Type-Options", "nosniff")

	// Handle HTTPError
	if httpErr, ok := httperrors.Unwrap(err); ok {
		_, statusCode, data := httperrors.Parse(httpErr)
		w.WriteHeader(statusCode)
		json.NewEncoder(w).Encode(data)
		return
	}

	// Default error handling
	var internalErr *internalError
	if errors.As(err, &internalErr) {
		// Log underlying error for internal errors
		log.Printf("[ERROR] %s %s: %v", r.Method, r.URL.Path, fmt.Sprintf("%s: %s", internalErr.message, internalErr.err.Error()))
		w.WriteHeader(http.StatusInternalServerError)
	} else {
		w.WriteHeader(http.StatusBadRequest)
	}

	json.NewEncoder(w).Encode(JSON{"error": err.Error()})
}

// InternalError wraps an error with a user-friendly message for client responses.
// If message is empty, it defaults to "Something went wrong".
//
// When used with the default error handler, it logs the underlying error
// (with request method and path) while returning only the user-friendly message to the client.
// This prevents internal implementation details from leaking while maintaining debug visibility.
//
//	user, err := getUser(id)
//	if err != nil {
//	    // Logs: "[ERROR] GET /api/users/123: Failed to retrieve user: sql: no rows in result set"
//	    // Returns to client: {"error": "Failed to retrieve user"}
//	    return httpx.InternalError(err, "Failed to retrieve user")
//	}
func InternalError(err error, message string) error {
	if message == "" {
		message = "Something went wrong"
	}
	return &internalError{err: err, message: message}
}

// internalError wraps an error with a user-friendly message.
// The default error handler logs the underlying error with request details
// and returns the user-friendly message to clients.
type internalError struct {
	err     error
	message string
}

func (e *internalError) Error() string { return e.message }

func (e *internalError) Unwrap() error { return e.err }
