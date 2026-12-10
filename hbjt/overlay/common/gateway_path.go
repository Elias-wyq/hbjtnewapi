package common

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const gatewayPath = "/gateway"
const gatewayPathHeader = "X-NewAPI-Base-Path"

func GatewayCookiePath(r *http.Request, path string) string {
	if r.Header.Get(gatewayPathHeader) == gatewayPath {
		return gatewayPath + path
	}
	return path
}

// ServeGatewayPath also accepts the prefix on direct connections. An ingress
// that strips /gateway/ can keep forwarding to the existing root routes.
func ServeGatewayPath(engine *gin.Engine) http.Handler {
	// Accept collection URLs with or without the final slash before Gin can
	// redirect them to a domain-root URL behind a prefix-stripping ingress.
	routes := engine.Routes()
	registered := make(map[string]bool, len(routes))
	for _, route := range routes {
		registered[route.Method+" "+route.Path] = true
	}
	collections := make(map[string]bool)
	for _, route := range routes {
		path := route.Path
		if path != "/" && strings.HasSuffix(path, "/") && !strings.ContainsAny(path, ":*") {
			bare := route.Method + " " + strings.TrimSuffix(path, "/")
			if !registered[bare] {
				collections[bare] = true
			}
		}
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if collections[r.Method+" "+r.URL.Path] {
			cloned := r.Clone(r.Context())
			cloned.URL.Path += "/"
			if cloned.URL.RawPath != "" {
				cloned.URL.RawPath += "/"
			}
			cloned.RequestURI = cloned.URL.RequestURI()
			r = cloned
		}
		engine.ServeHTTP(w, r)
	})
	mounted := http.StripPrefix(gatewayPath, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header = r.Header.Clone()
		r.Header.Set(gatewayPathHeader, gatewayPath)
		r.RequestURI = r.URL.RequestURI()
		next.ServeHTTP(w, r)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == gatewayPath:
			target := *r.URL
			target.Path = gatewayPath + "/"
			target.RawPath = ""
			http.Redirect(w, r, target.RequestURI(), http.StatusPermanentRedirect)
		case strings.HasPrefix(r.URL.Path, gatewayPath+"/"):
			mounted.ServeHTTP(w, r)
		default:
			next.ServeHTTP(w, r)
		}
	})
}
