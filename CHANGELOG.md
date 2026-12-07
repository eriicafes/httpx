# httpx

## 0.6.0

### Minor Changes

- 2aa10ba: Take error handlers only from Fallback, not from muxes that implement ErrorHandler
- 2aa10ba: Add Mux.Lookup and Mux.RouteHandler, and rename Mux.Mux to Mux.Unwrap

## 0.5.0

### Minor Changes

- d273bc4: Handle embedded structs like encoding/json

## 0.4.0

### Minor Changes

- 7029e63: Rename SubMux to Mux and add it to Mux interface
- 7029e63: Add httpx.Group func for grouping routes with prefix
- 7029e63: Add MuxPrefix func
- 7029e63: Add openapi package

## 0.3.0

### Minor Changes

- da4a182: Add session package
- da4a182: Add httperrors package
- da4a182: Add contextkey package

## 0.2.0

### Minor Changes

- abe48ab: Initial release
