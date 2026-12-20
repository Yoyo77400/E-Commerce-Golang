package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yoyo77400/E-Commerce-Golang/internal/store"
)

// Envoie une requête au routeur complet. Le store est nil : seuls les chemins
// qui répondent avant d'accéder à la base sont testés ici.
func serve(t *testing.T, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux, nil)

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestBearerToken(t *testing.T) {
	tests := []struct {
		header string
		want   string
		wantOK bool
	}{
		{"Bearer abc", "abc", true},
		{"", "", false},
		{"Bearer ", "", false},
		{"Token abc", "", false},
	}
	for _, tt := range tests {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", tt.header)
		got, ok := bearerToken(req)
		if ok != tt.wantOK || (ok && got != tt.want) {
			t.Errorf("bearerToken(%q) = %q, %v ; attendu %q, %v", tt.header, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestWriteError(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, http.StatusNotFound, "not found")

	if rec.Code != http.StatusNotFound {
		t.Errorf("statut = %d ; attendu %d", rec.Code, http.StatusNotFound)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q ; attendu application/json", got)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"not found"}` {
		t.Errorf("corps = %s", got)
	}
}

func TestWriteInternalErrorHidesCause(t *testing.T) {
	rec := httptest.NewRecorder()
	writeInternalError(rec, errors.New("secret database detail"))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("statut = %d ; attendu %d", rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("la cause réelle est renvoyée au client : %s", rec.Body.String())
	}
}

func TestNormalizeEmail(t *testing.T) {
	if got := normalizeEmail("  Jean.Dupont@Mail.FR "); got != "jean.dupont@mail.fr" {
		t.Errorf("normalizeEmail = %q ; attendu jean.dupont@mail.fr", got)
	}
}

func TestIsValidRole(t *testing.T) {
	tests := map[string]bool{"customer": true, "admin": true, "": false, "Admin": false}
	for role, want := range tests {
		if got := isValidRole(role); got != want {
			t.Errorf("isValidRole(%q) = %v ; attendu %v", role, got, want)
		}
	}
}

func TestReadPriceParam(t *testing.T) {
	tests := []struct {
		query  string
		want   *int64
		wantOK bool
	}{
		{"", nil, true},
		{"min_price=1999", ptr(int64(1999)), true},
		{"min_price=-1", nil, false},
		{"min_price=abc", nil, false},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/products?"+tt.query, nil)
		got, ok := readPriceParam(rec, req, "min_price")

		if ok != tt.wantOK {
			t.Errorf("readPriceParam(%q) ok = %v ; attendu %v", tt.query, ok, tt.wantOK)
			continue
		}
		if !ok && rec.Code != http.StatusBadRequest {
			t.Errorf("readPriceParam(%q) statut = %d ; attendu 400", tt.query, rec.Code)
		}
		if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
			t.Errorf("readPriceParam(%q) = %v ; attendu %v", tt.query, got, tt.want)
		}
	}
}

func TestReadProductInput(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		wantOK bool
	}{
		{"valide", `{"name":" Stylo ","category":" Bureau ","price_cents":150,"vat_rate_bp":2000}`, true},
		{"nom manquant", `{"category":"Bureau","price_cents":150}`, false},
		{"prix négatif", `{"name":"Stylo","category":"Bureau","price_cents":-1}`, false},
		{"prix trop élevé", `{"name":"Stylo","category":"Bureau","price_cents":1000000001}`, false},
		{"JSON invalide", `{`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/admin/products", strings.NewReader(tt.body))
			in, ok := readProductInput(rec, req)

			if ok != tt.wantOK {
				t.Fatalf("ok = %v ; attendu %v (corps : %s)", ok, tt.wantOK, rec.Body.String())
			}
			if !ok && rec.Code != http.StatusBadRequest {
				t.Errorf("statut = %d ; attendu 400", rec.Code)
			}
			if ok && (in.Name != "Stylo" || in.Category != "Bureau") {
				t.Errorf("champs non nettoyés : %+v", in)
			}
		})
	}
}

func TestWriteUserError(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{store.ErrNotFound, http.StatusNotFound},
		{store.ErrConflict, http.StatusConflict},
		{errors.New("autre"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		writeUserError(rec, tt.err)
		if rec.Code != tt.want {
			t.Errorf("writeUserError(%v) statut = %d ; attendu %d", tt.err, rec.Code, tt.want)
		}
	}
}

func TestHandlersRejectInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"inscription JSON invalide", http.MethodPost, "/auth/register", `{`},
		{"inscription email invalide", http.MethodPost, "/auth/register", `{"email":"pas-un-email","password":"motdepasse"}`},
		{"inscription mot de passe court", http.MethodPost, "/auth/register", `{"email":"a@b.fr","password":"court"}`},
		{"connexion JSON invalide", http.MethodPost, "/auth/login", `{`},
		{"réinitialisation mot de passe court", http.MethodPost, "/auth/password/reset", `{"code":"ABC","password":"court"}`},
		{"filtre de prix invalide", http.MethodGet, "/products?max_ttc=abc", ``},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(t, tt.method, tt.path, tt.body, nil)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("statut = %d ; attendu 400 (corps : %s)", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestProtectedRoutesRequireToken(t *testing.T) {
	routes := []struct{ method, path string }{
		{http.MethodGet, "/me"},
		{http.MethodPost, "/auth/logout"},
		{http.MethodGet, "/cart"},
		{http.MethodPost, "/cart/pay"},
		{http.MethodGet, "/orders"},
		{http.MethodGet, "/admin/users"},
		{http.MethodPost, "/admin/products"},
		{http.MethodPatch, "/admin/orders/CMD-ABCDEF"},
		{http.MethodPost, "/admin/orders"},
	}
	for _, route := range routes {
		for _, header := range []string{"", "Token abc"} {
			rec := serve(t, route.method, route.path, "", map[string]string{"Authorization": header})
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s (Authorization %q) statut = %d ; attendu 401",
					route.method, route.path, header, rec.Code)
			}
		}
	}
}

func ptr[T any](v T) *T { return &v }
