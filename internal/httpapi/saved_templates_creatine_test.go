package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"podhod/server/internal/httpapi"
	"podhod/server/internal/service"
)

func TestSavedTemplatesAndCreatineScopesAndStrictJSON(t *testing.T) {
	t.Parallel()
	for _, resource := range []struct{ name, path, scope string }{
		{name: "templates", path: "/v1/saved-templates", scope: "schedule"},
		{name: "creatine", path: "/v1/creatine/2026-11-11", scope: "workout"},
	} {
		t.Run(resource.name, func(t *testing.T) {
			t.Parallel()
			for _, tc := range []struct {
				name, method, owner, body string
				scopes                    []string
				status                    int
			}{
				{name: "anonymous read", method: "GET", status: 401},
				{name: "anonymous write", method: "PUT", status: 401},
				{name: "wrong read scope", method: "GET", owner: "owner", scopes: []string{"catalog:read"}, status: 403},
				{name: "read cannot write", method: "PUT", owner: "owner", scopes: []string{resource.scope + ":read"}, status: 403},
				{name: "foreign owner", method: "PUT", owner: "owner", scopes: []string{resource.scope + ":write"},
					body: `{"owner":"foreign"}`, status: 400},
				{name: "unknown field", method: "PUT", owner: "owner", scopes: []string{resource.scope + ":write"},
					body: `{"document":{"version":1,"hidden":true}}`, status: 400},
				{name: "trailing json", method: "PUT", owner: "owner", scopes: []string{resource.scope + ":write"},
					body: `{} {}`, status: 400},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					verify := func(context.Context, string, *http.Request) (*sdkauth.TokenInfo, error) {
						return &sdkauth.TokenInfo{UserID: tc.owner, Scopes: tc.scopes, Expiration: time.Now().Add(time.Hour)}, nil
					}
					handler := sdkauth.RequireBearerToken(verify, nil)(httpapi.New(service.New(nil)))
					request := httptest.NewRequest(tc.method, resource.path, strings.NewReader(tc.body))
					request.Header.Set("Authorization", "Bearer fixture")
					response := httptest.NewRecorder()
					handler.ServeHTTP(response, request)
					if response.Code != tc.status {
						t.Fatalf("HTTP %d, want %d: %s", response.Code, tc.status, response.Body.String())
					}
				})
			}
		})
	}
}
