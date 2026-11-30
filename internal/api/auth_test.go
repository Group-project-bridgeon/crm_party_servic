package api_test

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/group-project/crm_party_service/internal/api"
	httpHandler "github.com/group-project/crm_party_service/internal/handler/http"
	"github.com/group-project/crm_party_service/internal/security"
)

type mockPinger struct{}

func (m *mockPinger) Ping(ctx any) error {
	return nil
}

func makeToken(t *testing.T, key *rsa.PrivateKey, issuer, aud string, lifetime time.Duration, perms []string) string {
	t.Helper()
	now := time.Now().UTC()
	uid := uuid.New()
	tv := int32(0)
	payload := map[string]any{
		"user_id":       uid.String(),
		"email":         "auth_test@erp.local",
		"token_version": tv,
		"permissions":   perms,
		"iss":           issuer,
		"sub":           uid.String(),
		"aud":           []string{aud},
		"iat":           now.Unix(),
		"nbf":           now.Unix(),
		"exp":           now.Add(lifetime).Unix(),
	}

	hBytes, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT"})
	pBytes, _ := json.Marshal(payload)
	hB64 := base64.RawURLEncoding.EncodeToString(hBytes)
	pB64 := base64.RawURLEncoding.EncodeToString(pBytes)
	signingInput := hB64 + "." + pB64

	hasher := sha256.New()
	hasher.Write([]byte(signingInput))
	digest := hasher.Sum(nil)

	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func buildPureApp(t *testing.T, key *rsa.PublicKey) *fiber.App {
	t.Helper()
	app := fiber.New()
	api.SetupMiddlewares(app)

	verifier, err := security.NewVerifier(key, "erp-auth", "erp-api")
	if err != nil {
		t.Fatalf("NewVerifier failed: %v", err)
	}

	api.RegisterRoutes(app, nil, api.Handlers{
		Party:        httpHandler.NewPartyHandler(nil),
		Organization: httpHandler.NewOrganizationHandler(nil),
		Individual:   httpHandler.NewIndividualHandler(nil),
		Customer:     httpHandler.NewCustomerHandler(nil),
		Supplier:     httpHandler.NewSupplierHandler(nil),
		Address:      httpHandler.NewAddressHandler(nil),
		Contact:      httpHandler.NewContactHandler(nil),
		Note:         httpHandler.NewNoteHandler(nil),
		Composite:    httpHandler.NewCompositeHandler(nil),
	}, verifier)

	return app
}

// 1. Test Unprotected Operational Endpoints
func TestOperationalEndpointsRemainPublic(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	app := buildPureApp(t, &key.PublicKey)

	for _, path := range []string{"/health", "/ready", "/metrics"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("request %s failed: %v", path, err)
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			t.Fatalf("operational endpoint %s returned %d (should be public)", path, resp.StatusCode)
		}
	}
}

// 2. Test Token Failure Conditions (401 Unauthorized)
func TestJWTAuthenticationFailures(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	wrongKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	app := buildPureApp(t, &key.PublicKey)

	targetEndpoint := "/api/v1/party/parties"

	cases := []struct {
		name       string
		header     string
		wantStatus int
		wantWWW    bool
	}{
		{
			name:       "Missing Authorization header",
			header:     "",
			wantStatus: http.StatusUnauthorized,
			wantWWW:    true,
		},
		{
			name:       "Empty Authorization header",
			header:     "   ",
			wantStatus: http.StatusUnauthorized,
			wantWWW:    true,
		},
		{
			name:       "Wrong scheme Basic",
			header:     "Basic dXNlcjpwYXNz",
			wantStatus: http.StatusUnauthorized,
			wantWWW:    true,
		},
		{
			name:       "Malformed Bearer token",
			header:     "Bearer invalid.token.payload",
			wantStatus: http.StatusUnauthorized,
			wantWWW:    true,
		},
		{
			name:       "Wrong signature key",
			header:     "Bearer " + makeToken(t, wrongKey, "erp-auth", "erp-api", 5*time.Minute, []string{"party.parties:read"}),
			wantStatus: http.StatusUnauthorized,
			wantWWW:    true,
		},
		{
			name:       "Expired token",
			header:     "Bearer " + makeToken(t, key, "erp-auth", "erp-api", -5*time.Minute, []string{"party.parties:read"}),
			wantStatus: http.StatusUnauthorized,
			wantWWW:    true,
		},
		{
			name:       "Wrong issuer",
			header:     "Bearer " + makeToken(t, key, "wrong-auth", "erp-api", 5*time.Minute, []string{"party.parties:read"}),
			wantStatus: http.StatusUnauthorized,
			wantWWW:    true,
		},
		{
			name:       "Wrong audience",
			header:     "Bearer " + makeToken(t, key, "erp-auth", "wrong-api", 5*time.Minute, []string{"party.parties:read"}),
			wantStatus: http.StatusUnauthorized,
			wantWWW:    true,
		},
		{
			name:       "Lifetime exceeds 15m",
			header:     "Bearer " + makeToken(t, key, "erp-auth", "erp-api", 16*time.Minute, []string{"party.parties:read"}),
			wantStatus: http.StatusUnauthorized,
			wantWWW:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, targetEndpoint, nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("unexpected request error: %v", err)
			}
			if resp.StatusCode != tc.wantStatus {
				t.Errorf("got status %d, want %d", resp.StatusCode, tc.wantStatus)
			}
			if tc.wantWWW && resp.Header.Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("expected WWW-Authenticate: Bearer header, got: %s", resp.Header.Get("WWW-Authenticate"))
			}
		})
	}
}

// 3. Test Authorization Failures (403 Forbidden)
func TestJWTPermissionRejections(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	app := buildPureApp(t, &key.PublicKey)
	targetEndpoint := "/api/v1/party/parties"

	cases := []struct {
		name        string
		permissions []string
		wantStatus  int
	}{
		{
			name:        "Empty permissions slice",
			permissions: []string{},
			wantStatus:  http.StatusForbidden,
		},
		{
			name:        "Different resource permission",
			permissions: []string{"party.customers:read"},
			wantStatus:  http.StatusForbidden,
		},
		{
			name:        "Different action permission",
			permissions: []string{"party.parties:create"},
			wantStatus:  http.StatusForbidden,
		},
		{
			name:        "Broad write instead of read",
			permissions: []string{"party.parties:write"},
			wantStatus:  http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tok := makeToken(t, key, "erp-auth", "erp-api", 5*time.Minute, tc.permissions)
			req := httptest.NewRequest(http.MethodGet, targetEndpoint, nil)
			req.Header.Set("Authorization", "Bearer "+tok)

			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.StatusCode != tc.wantStatus {
				t.Errorf("got status %d, want %d", resp.StatusCode, tc.wantStatus)
			}
		})
	}
}

type BusinessEndpoint struct {
	Method     string
	Path       string
	Permission string
	Body       string
}

// 4. Test All 50 Registered Business Endpoints Under /api/v1/party/...
func TestAll50BusinessEndpointsEnforcePermissions(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	app := buildPureApp(t, &key.PublicKey)

	sampleUUID := "11111111-2222-3333-4444-555555555555"

	endpoints := []BusinessEndpoint{
		// 1. Parties (7)
		{Method: "POST", Path: "/api/v1/party/parties", Permission: "party.parties:create", Body: `{"party_type":"INDIVIDUAL","display_name":"Test"}`},
		{Method: "GET", Path: "/api/v1/party/parties", Permission: "party.parties:read"},
		{Method: "GET", Path: "/api/v1/party/parties/" + sampleUUID, Permission: "party.parties:read"},
		{Method: "PUT", Path: "/api/v1/party/parties/" + sampleUUID, Permission: "party.parties:update", Body: `{"display_name":"Updated"}`},
		{Method: "PATCH", Path: "/api/v1/party/parties/" + sampleUUID + "/status", Permission: "party.parties:update", Body: `{"is_active":true}`},
		{Method: "DELETE", Path: "/api/v1/party/parties/" + sampleUUID, Permission: "party.parties:delete"},
		{Method: "GET", Path: "/api/v1/party/parties/" + sampleUUID + "/360", Permission: "party.parties:read"},

		// 2. Organizations (3)
		{Method: "POST", Path: "/api/v1/party/organizations", Permission: "party.organizations:create", Body: `{"party_id":"` + sampleUUID + `"}`},
		{Method: "GET", Path: "/api/v1/party/organizations/" + sampleUUID, Permission: "party.organizations:read"},
		{Method: "PUT", Path: "/api/v1/party/organizations/" + sampleUUID, Permission: "party.organizations:update", Body: `{"industry":"Tech"}`},

		// 3. Individuals (3)
		{Method: "POST", Path: "/api/v1/party/individuals", Permission: "party.individuals:create", Body: `{"party_id":"` + sampleUUID + `","first_name":"Jane"}`},
		{Method: "GET", Path: "/api/v1/party/individuals/" + sampleUUID, Permission: "party.individuals:read"},
		{Method: "PUT", Path: "/api/v1/party/individuals/" + sampleUUID, Permission: "party.individuals:update", Body: `{"first_name":"Jane"}`},

		// 4. Customers (9)
		{Method: "POST", Path: "/api/v1/party/customers", Permission: "party.customers:create", Body: `{"party_id":"` + sampleUUID + `"}`},
		{Method: "GET", Path: "/api/v1/party/customers", Permission: "party.customers:read"},
		{Method: "GET", Path: "/api/v1/party/customers/" + sampleUUID, Permission: "party.customers:read"},
		{Method: "GET", Path: "/api/v1/party/customers/party/" + sampleUUID, Permission: "party.customers:read"},
		{Method: "PUT", Path: "/api/v1/party/customers/" + sampleUUID, Permission: "party.customers:update", Body: `{"credit_status":"ACTIVE"}`},
		{Method: "POST", Path: "/api/v1/party/customers/composite", Permission: "party.customers:create", Body: `{"party_type":"INDIVIDUAL","display_name":"Cust"}`},
		{Method: "POST", Path: "/api/v1/party/customers/" + sampleUUID + "/user-accounts", Permission: "party.customers:create", Body: `{"user_id":"` + sampleUUID + `"}`},
		{Method: "GET", Path: "/api/v1/party/customers/" + sampleUUID + "/user-accounts", Permission: "party.customers:read"},
		{Method: "PATCH", Path: "/api/v1/party/customers/user-accounts/" + sampleUUID + "/status", Permission: "party.customers:update", Body: `{"is_active":true}`},

		// 5. Suppliers (9)
		{Method: "POST", Path: "/api/v1/party/suppliers", Permission: "party.suppliers:create", Body: `{"party_id":"` + sampleUUID + `"}`},
		{Method: "GET", Path: "/api/v1/party/suppliers", Permission: "party.suppliers:read"},
		{Method: "GET", Path: "/api/v1/party/suppliers/" + sampleUUID, Permission: "party.suppliers:read"},
		{Method: "GET", Path: "/api/v1/party/suppliers/party/" + sampleUUID, Permission: "party.suppliers:read"},
		{Method: "PUT", Path: "/api/v1/party/suppliers/" + sampleUUID, Permission: "party.suppliers:update", Body: `{"payment_terms_days":30}`},
		{Method: "POST", Path: "/api/v1/party/suppliers/composite", Permission: "party.suppliers:create", Body: `{"party_type":"ORGANIZATION","display_name":"Supp"}`},
		{Method: "POST", Path: "/api/v1/party/suppliers/" + sampleUUID + "/user-accounts", Permission: "party.suppliers:create", Body: `{"user_id":"` + sampleUUID + `"}`},
		{Method: "GET", Path: "/api/v1/party/suppliers/" + sampleUUID + "/user-accounts", Permission: "party.suppliers:read"},
		{Method: "PATCH", Path: "/api/v1/party/suppliers/user-accounts/" + sampleUUID + "/status", Permission: "party.suppliers:update", Body: `{"is_active":true}`},

		// 6. Addresses (5)
		{Method: "POST", Path: "/api/v1/party/parties/" + sampleUUID + "/addresses", Permission: "party.addresses:create", Body: `{"address_type":"BILLING"}`},
		{Method: "GET", Path: "/api/v1/party/parties/" + sampleUUID + "/addresses", Permission: "party.addresses:read"},
		{Method: "GET", Path: "/api/v1/party/addresses/" + sampleUUID, Permission: "party.addresses:read"},
		{Method: "PUT", Path: "/api/v1/party/addresses/" + sampleUUID, Permission: "party.addresses:update", Body: `{"city":"New York"}`},
		{Method: "DELETE", Path: "/api/v1/party/addresses/" + sampleUUID, Permission: "party.addresses:delete"},

		// 7. Contacts & Contact Persons (10)
		{Method: "POST", Path: "/api/v1/party/parties/" + sampleUUID + "/contacts", Permission: "party.contacts:create", Body: `{"contact_type":"EMAIL"}`},
		{Method: "GET", Path: "/api/v1/party/parties/" + sampleUUID + "/contacts", Permission: "party.contacts:read"},
		{Method: "GET", Path: "/api/v1/party/contacts/" + sampleUUID, Permission: "party.contacts:read"},
		{Method: "PUT", Path: "/api/v1/party/contacts/" + sampleUUID, Permission: "party.contacts:update", Body: `{"label":"Work"}`},
		{Method: "DELETE", Path: "/api/v1/party/contacts/" + sampleUUID, Permission: "party.contacts:delete"},

		{Method: "POST", Path: "/api/v1/party/parties/" + sampleUUID + "/contact-persons", Permission: "party.contact-persons:create", Body: `{"first_name":"Alice"}`},
		{Method: "GET", Path: "/api/v1/party/parties/" + sampleUUID + "/contact-persons", Permission: "party.contact-persons:read"},
		{Method: "GET", Path: "/api/v1/party/contact-persons/" + sampleUUID, Permission: "party.contact-persons:read"},
		{Method: "PUT", Path: "/api/v1/party/contact-persons/" + sampleUUID, Permission: "party.contact-persons:update", Body: `{"first_name":"Alice"}`},
		{Method: "DELETE", Path: "/api/v1/party/contact-persons/" + sampleUUID, Permission: "party.contact-persons:delete"},

		// 8. Notes (4)
		{Method: "POST", Path: "/api/v1/party/parties/" + sampleUUID + "/notes", Permission: "party.notes:create", Body: `{"content":"Test Note"}`},
		{Method: "GET", Path: "/api/v1/party/parties/" + sampleUUID + "/notes", Permission: "party.notes:read"},
		{Method: "GET", Path: "/api/v1/party/notes/" + sampleUUID, Permission: "party.notes:read"},
		{Method: "DELETE", Path: "/api/v1/party/notes/" + sampleUUID, Permission: "party.notes:delete"},
	}

	if len(endpoints) != 50 {
		t.Fatalf("expected exactly 50 endpoints in verification table, got %d", len(endpoints))
	}

	tokenNoPerms := makeToken(t, key, "erp-auth", "erp-api", 5*time.Minute, []string{})

	for _, ep := range endpoints {
		routeKey := ep.Method + " " + ep.Path

		// A. Verify 401 Unauthorized without token
		{
			req := httptest.NewRequest(ep.Method, ep.Path, strings.NewReader(ep.Body))
			if ep.Body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("%s failed: %v", routeKey, err)
			}
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s without token: expected 401 Unauthorized, got %d", routeKey, resp.StatusCode)
			}
			if resp.Header.Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("%s missing WWW-Authenticate header on 401", routeKey)
			}
		}

		// B. Verify 403 Forbidden with valid token but empty permissions
		{
			req := httptest.NewRequest(ep.Method, ep.Path, strings.NewReader(ep.Body))
			req.Header.Set("Authorization", "Bearer "+tokenNoPerms)
			if ep.Body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("%s failed: %v", routeKey, err)
			}
			if resp.StatusCode != http.StatusForbidden {
				t.Errorf("%s with empty permissions: expected 403 Forbidden, got %d", routeKey, resp.StatusCode)
			}
		}

		// C. Verify authorization succeeds with exact required permission (neither 401 nor 403)
		{
			tokenExact := makeToken(t, key, "erp-auth", "erp-api", 5*time.Minute, []string{ep.Permission})
			req := httptest.NewRequest(ep.Method, ep.Path, bytes.NewReader([]byte(ep.Body)))
			req.Header.Set("Authorization", "Bearer "+tokenExact)
			if ep.Body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("%s failed: %v", routeKey, err)
			}
			if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
				t.Errorf("%s with exact permission %s: blocked with status %d (wanted non-401/403)", routeKey, ep.Permission, resp.StatusCode)
			}
		}
	}
}
