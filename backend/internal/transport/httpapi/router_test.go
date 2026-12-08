package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/google/uuid"
)

func TestHTTPSCookieCSRFCORSAndRevocation(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	auth := authorization.NewService(dbgen.New(pool))
	service, err := identity.NewService(pool, auth)
	if err != nil {
		t.Fatal(err)
	}
	password := uuid.NewString()
	if err := service.Bootstrap(ctx, password); err != nil {
		t.Fatal(err)
	}
	router := NewRouter(service, auth, []string{"https://console.example"}, slog.New(slog.NewTextHandler(io.Discard, nil)), pool)
	plain := httptest.NewRecorder()
	router.ServeHTTP(plain, httptest.NewRequest("GET", "http://localhost/api/v1/health", nil))
	if plain.Code != 403 {
		t.Fatal("plaintext must be rejected")
	}
	server := httptest.NewTLSServer(router)
	defer server.Close()
	client := server.Client()
	perform := func(method, path, body, csrf, origin string, cookie *http.Cookie) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "ai-devops")
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := res.Body.Close(); err != nil {
				t.Error("close HTTP response body")
			}
		})
		return res
	}
	payload, _ := json.Marshal(identity.LoginInput{Username: "admin", Password: password})
	res := perform("POST", "/api/v1/auth/login", string(payload), "", "https://attacker.example", nil)
	if res.StatusCode != 403 {
		t.Fatal("untrusted origins must be rejected")
	}
	res = perform("POST", "/api/v1/auth/login", string(payload), "", "https://console.example", nil)
	if res.StatusCode != 200 {
		t.Fatalf("login failed: %d", res.StatusCode)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == cookieName {
			cookie = c
		}
	}
	if cookie == nil || !cookie.Secure || !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("session cookie is not hardened")
	}
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.CSRFToken == "" {
		t.Fatal("CSRF token missing")
	}
	res = perform("POST", "/api/v1/departments", `{"name":"blocked","parent_id":""}`, "", "https://console.example", cookie)
	if res.StatusCode != 403 {
		t.Fatal("CSRF-free write must fail")
	}
	for _, method := range []string{"PUT", "DELETE"} {
		res = perform(method, "/api/v1/users/"+uuid.NewString(), "{}", "", "https://console.example", cookie)
		if res.StatusCode != 403 {
			t.Fatalf("CSRF-free %s must fail: %d", method, res.StatusCode)
		}
	}
	res = perform("POST", "/api/v1/departments", `{"name":"blocked","parent_id":"","role":"admin"}`, body.CSRFToken, "https://console.example", cookie)
	if res.StatusCode != 400 {
		t.Fatal("unknown write fields must fail")
	}
	res = perform("POST", "/api/v1/departments", `{"name":"`+strings.Repeat("x", 40000)+`","parent_id":""}`, body.CSRFToken, "https://console.example", cookie)
	if res.StatusCode != 413 {
		t.Fatalf("oversized payload must be rejected: %d", res.StatusCode)
	}
	res = perform("POST", "/api/v1/departments", `{"name":"研发部","parent_id":""}`, body.CSRFToken, "https://console.example", cookie)
	if res.StatusCode != 201 {
		t.Fatalf("authorized create failed: %d", res.StatusCode)
	}
	res = perform("POST", "/api/v1/auth/logout", "{}", body.CSRFToken, "https://console.example", cookie)
	if res.StatusCode != 204 {
		t.Fatal("logout failed")
	}
	res = perform("GET", "/api/v1/me", "", "", "https://console.example", cookie)
	if res.StatusCode != 401 {
		t.Fatal("revoked cookie must not authenticate")
	}
	contents, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(contents, []byte(password)) {
		t.Fatal("error response leaked credentials")
	}
}
