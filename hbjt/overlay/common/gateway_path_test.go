package common

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGatewayCollectionURLs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/api/channel/", func(c *gin.Context) {
		c.String(http.StatusOK, c.Request.URL.RawQuery)
	})
	engine.GET("/api/data/", func(c *gin.Context) { c.Status(http.StatusUnauthorized) })
	engine.POST("/api/token/", func(c *gin.Context) {
		body, _ := io.ReadAll(c.Request.Body)
		c.String(http.StatusOK, string(body))
	})
	engine.GET("/api/distinct", func(c *gin.Context) { c.String(http.StatusOK, "bare") })
	engine.GET("/api/distinct/", func(c *gin.Context) { c.String(http.StatusOK, "slash") })
	handler := ServeGatewayPath(engine)
	for _, prefix := range []string{"", "/gateway"} {
		for _, path := range []string{"/api/channel", "/api/channel/"} {
			t.Run(prefix+path, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, prefix+path+"?tag_mode=false&p=2", nil)
				req.Header.Set(gatewayPathHeader, gatewayPath)
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, req)
				if w.Code != http.StatusOK || w.Header().Get("Location") != "" || !strings.Contains(w.Body.String(), "tag_mode=false&p=2") {
					t.Fatalf("status=%d location=%q body=%s", w.Code, w.Header().Get("Location"), w.Body.String())
				}
			})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, prefix+"/api/data?default_time=hour", nil))
		if w.Code != http.StatusUnauthorized || w.Header().Get("Location") != "" {
			t.Fatalf("auth was bypassed or redirected: %d", w.Code)
		}
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, prefix+"/api/token", strings.NewReader("request-body")))
		if w.Code != http.StatusOK || w.Body.String() != "request-body" {
			t.Fatalf("POST body was lost: %d %s", w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/gateway/api/distinct", nil))
	if w.Body.String() != "bare" {
		t.Fatal("existing route was changed")
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/gateway/api/missing", nil))
	if w.Code != http.StatusNotFound {
		t.Fatal("missing route was accepted")
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/gateway?keep=1", nil))
	if w.Code != http.StatusPermanentRedirect || w.Header().Get("Location") != "/gateway/?keep=1" {
		t.Fatalf("mount redirect changed: %d %q", w.Code, w.Header().Get("Location"))
	}
}
