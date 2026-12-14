package daemon

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// specOperations returns each operation in api/openapi.yaml as "METHOD
// /path", from the two-space-indented keys of its paths section.
func specOperations(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var ops []string
	path, inPaths := "", false
	for _, line := range strings.Split(string(b), "\n") {
		key, _, _ := strings.Cut(strings.TrimSpace(line), ":")
		switch indent := len(line) - len(strings.TrimLeft(line, " ")); {
		case key == "" || strings.HasPrefix(key, "#"):
		case indent == 0:
			inPaths = key == "paths"
		case !inPaths:
		case indent == 2:
			path = key
		case indent == 4 && slices.Contains([]string{"get", "put", "post", "delete", "patch", "head", "options"}, key):
			ops = append(ops, strings.ToUpper(key)+" "+path)
		}
	}
	return ops
}

// TestOpenAPIMatchesRoutes checks api/openapi.yaml against the router:
// every documented operation reaches a route, and every route is
// documented.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	routes := newServer(Info{}, nil, nil).routes()
	mux := http.NewServeMux()
	for pattern, h := range routes {
		mux.HandleFunc(pattern, h)
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	documented := map[string]bool{}
	for _, op := range specOperations(t) {
		method, path, _ := strings.Cut(op, " ")
		_, pattern := mux.Handler(httptest.NewRequest(method, param.ReplaceAllString(path, "x"), nil))
		if pattern == "" {
			t.Errorf("api/openapi.yaml documents %s, which no route serves", op)
		}
		documented[pattern] = true
	}
	for pattern := range routes {
		if !documented[pattern] {
			t.Errorf("route %s is missing from api/openapi.yaml", pattern)
		}
	}
}

// TestUnknownRouteError checks that the router's own 404 and 405 answers
// are in the API's error format, as every handler's are.
func TestUnknownRouteError(t *testing.T) {
	srv, _ := machine(t, "linux")
	for _, tc := range []struct {
		method, path string
		code         int
		allow        string
	}{
		{"GET", "/v1/nope", http.StatusNotFound, ""},
		{"PATCH", "/v1/sandboxes", http.StatusMethodNotAllowed, "GET, HEAD, POST"},
	} {
		req, _ := http.NewRequest(tc.method, srv.URL+tc.path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var e Error
		err = json.NewDecoder(resp.Body).Decode(&e)
		resp.Body.Close()
		if resp.StatusCode != tc.code || resp.Header.Get("Content-Type") != "application/json" || err != nil || e.Message == "" || resp.Header.Get("Allow") != tc.allow {
			t.Errorf("%s %s = %d %s, Allow %q, %+v, %v; want %d with a JSON error, Allow %q", tc.method, tc.path,
				resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Allow"), e, err, tc.code, tc.allow)
		}
	}
}
