package apiclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Requête reçue par le faux serveur
type received struct {
	method string
	path   string // chemin + query
	auth   string
	body   string
}

// Faux serveur : enregistre la dernière requête et répond status + body.
func newServer(t *testing.T, status int, body string) (*Client, *received) {
	t.Helper()
	last := &received{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		*last = received{method: r.Method, path: r.URL.RequestURI(), auth: r.Header.Get("Authorization"), body: string(data)}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL + "/"), last
}

func TestAPIErrorAndIsUnauthorized(t *testing.T) {
	if got := (&APIError{StatusCode: 404, Message: "not found"}).Error(); got != "not found" {
		t.Errorf("Error() = %q ; attendu not found", got)
	}
	if got := (&APIError{StatusCode: 502}).Error(); got != "api: unexpected status 502" {
		t.Errorf("Error() sans message = %q", got)
	}

	tests := []struct {
		err  error
		want bool
	}{
		{&APIError{StatusCode: http.StatusUnauthorized}, true},
		{fmt.Errorf("contexte : %w", &APIError{StatusCode: http.StatusUnauthorized}), true},
		{&APIError{StatusCode: http.StatusForbidden}, false},
		{errors.New("réseau"), false},
	}
	for _, tt := range tests {
		if got := IsUnauthorized(tt.err); got != tt.want {
			t.Errorf("IsUnauthorized(%v) = %v ; attendu %v", tt.err, got, tt.want)
		}
	}
}

func TestProductFilterValues(t *testing.T) {
	zero, maxTTC := int64(0), int64(5000)
	filter := ProductFilter{Query: "stylo", Category: "Bureau", MinPrice: &zero, MaxTTC: &maxTTC}

	if got, want := filter.Values().Encode(), "category=Bureau&max_ttc=5000&min_price=0&q=stylo"; got != want {
		t.Errorf("Values() = %q ; attendu %q", got, want)
	}
	if got := (ProductFilter{}).Values().Encode(); got != "" {
		t.Errorf("filtre vide = %q ; attendu vide", got)
	}
}

func TestLoginStoresTokenAndLogoutClearsIt(t *testing.T) {
	client, last := newServer(t, http.StatusOK, `{"token":"abc","user":{"id":1,"email":"a@b.fr","role":"customer"}}`)

	resp, err := client.Login(context.Background(), "a@b.fr", "motdepasse")
	if err != nil {
		t.Fatalf("Login erreur = %v", err)
	}
	if resp.User.Email != "a@b.fr" || client.Token() != "abc" {
		t.Errorf("réponse %+v, jeton %q ; attendu a@b.fr et abc", resp, client.Token())
	}

	if _, err := client.GetCart(context.Background()); err != nil {
		t.Fatalf("GetCart erreur = %v", err)
	}
	if last.auth != "Bearer abc" {
		t.Errorf("Authorization = %q ; attendu Bearer abc", last.auth)
	}

	client.Logout(context.Background())
	if client.Token() != "" {
		t.Errorf("jeton après Logout = %q ; attendu vide", client.Token())
	}
}

func TestLoginFailureKeepsNoToken(t *testing.T) {
	client, _ := newServer(t, http.StatusUnauthorized, `{"error":"invalid email or password"}`)

	_, err := client.Login(context.Background(), "a@b.fr", "mauvais")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized || apiErr.Message != "invalid email or password" {
		t.Fatalf("erreur = %v ; attendu APIError 401 avec le message du serveur", err)
	}
	if client.Token() != "" {
		t.Errorf("jeton = %q ; attendu vide", client.Token())
	}
}

func TestErrorWithoutJSONBody(t *testing.T) {
	client, _ := newServer(t, http.StatusBadGateway, "bad gateway")

	err := client.Confirm(context.Background(), "CODE")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("erreur = %v ; attendu APIError 502", err)
	}
}

func TestPayCartReturnsReference(t *testing.T) {
	client, _ := newServer(t, http.StatusCreated, `{"reference":"CMD-ABCDEF"}`)

	ref, err := client.PayCart(context.Background(), "4242424242424242", "12/30", "123")
	if err != nil || ref != "CMD-ABCDEF" {
		t.Errorf("PayCart = %q, %v ; attendu CMD-ABCDEF", ref, err)
	}
}

// Chaque méthode du client doit appeler la bonne route avec le bon corps.
func TestRoutes(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name   string
		call   func(c *Client) error
		method string
		path   string
		body   map[string]any // nil = pas de corps
	}{
		{"Register", func(c *Client) error { _, err := c.Register(ctx, "a@b.fr", "motdepasse"); return err },
			http.MethodPost, "/auth/register", map[string]any{"email": "a@b.fr", "password": "motdepasse"}},
		{"Confirm", func(c *Client) error { return c.Confirm(ctx, "CODE") },
			http.MethodPost, "/auth/confirm", map[string]any{"code": "CODE"}},
		{"ForgotPassword", func(c *Client) error { return c.ForgotPassword(ctx, "a@b.fr") },
			http.MethodPost, "/auth/password/forgot", map[string]any{"email": "a@b.fr"}},
		{"ResetPassword", func(c *Client) error { return c.ResetPassword(ctx, "CODE", "motdepasse") },
			http.MethodPost, "/auth/password/reset", map[string]any{"code": "CODE", "password": "motdepasse"}},
		{"SearchProducts", func(c *Client) error { _, err := c.SearchProducts(ctx, ProductFilter{Query: "stylo"}); return err },
			http.MethodGet, "/products?q=stylo", nil},
		{"AddCartItem", func(c *Client) error { _, err := c.AddCartItem(ctx, "PDT-ABCDEF", 2); return err },
			http.MethodPost, "/cart/items", map[string]any{"product_reference": "PDT-ABCDEF", "quantity": float64(2)}},
		{"UpdateCartItem", func(c *Client) error { _, err := c.UpdateCartItem(ctx, "PDT-ABCDEF", 3); return err },
			http.MethodPatch, "/cart/items/PDT-ABCDEF", map[string]any{"quantity": float64(3)}},
		{"RemoveCartItem", func(c *Client) error { _, err := c.RemoveCartItem(ctx, "PDT-ABCDEF"); return err },
			http.MethodDelete, "/cart/items/PDT-ABCDEF", nil},
		{"ListOrders", func(c *Client) error { _, err := c.ListOrders(ctx); return err },
			http.MethodGet, "/orders", nil},
		{"CreateOrder", func(c *Client) error {
			_, err := c.CreateOrder(ctx, "a@b.fr", []OrderItemInput{{ProductReference: "PDT-ABCDEF", Quantity: 2}})
			return err
		},
			http.MethodPost, "/admin/orders", map[string]any{"customer_email": "a@b.fr",
				"items": []any{map[string]any{"product_reference": "PDT-ABCDEF", "quantity": float64(2)}}}},
		{"ListUsers", func(c *Client) error { _, err := c.ListUsers(ctx); return err },
			http.MethodGet, "/admin/users", nil},
		{"CreateUser", func(c *Client) error { _, err := c.CreateUser(ctx, "a@b.fr", "motdepasse", "admin", true); return err },
			http.MethodPost, "/admin/users", map[string]any{"email": "a@b.fr", "password": "motdepasse", "role": "admin", "confirmed": true}},
		{"SetUserRole", func(c *Client) error { _, err := c.SetUserRole(ctx, 7, "admin"); return err },
			http.MethodPatch, "/admin/users/7", map[string]any{"role": "admin"}},
		{"ConfirmUser", func(c *Client) error { _, err := c.ConfirmUser(ctx, 7); return err },
			http.MethodPost, "/admin/users/7/confirm", nil},
		{"DeleteUser", func(c *Client) error { return c.DeleteUser(ctx, 7) },
			http.MethodDelete, "/admin/users/7", nil},
		{"CreateProduct", func(c *Client) error { _, err := c.CreateProduct(ctx, ProductInput{Name: "Stylo"}); return err },
			http.MethodPost, "/admin/products", map[string]any{"name": "Stylo", "description": "", "category": "", "price_cents": float64(0), "vat_rate_bp": float64(0)}},
		{"UpdateProduct", func(c *Client) error {
			_, err := c.UpdateProduct(ctx, "PDT-ABCDEF", ProductInput{Name: "Stylo"})
			return err
		},
			http.MethodPut, "/admin/products/PDT-ABCDEF", map[string]any{"name": "Stylo", "description": "", "category": "", "price_cents": float64(0), "vat_rate_bp": float64(0)}},
		{"DeleteProduct", func(c *Client) error { return c.DeleteProduct(ctx, "PDT-ABCDEF") },
			http.MethodDelete, "/admin/products/PDT-ABCDEF", nil},
		{"ListAllOrders", func(c *Client) error { _, err := c.ListAllOrders(ctx); return err },
			http.MethodGet, "/admin/orders", nil},
		{"UpdateOrderStatus", func(c *Client) error { return c.UpdateOrderStatus(ctx, "CMD-ABCDEF", "cancelled", "rupture") },
			http.MethodPatch, "/admin/orders/CMD-ABCDEF", map[string]any{"status": "cancelled", "cancel_reason": "rupture"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// "null" se décode aussi bien dans un objet que dans une liste
			client, last := newServer(t, http.StatusOK, `null`)
			if err := tt.call(client); err != nil {
				t.Fatalf("erreur = %v", err)
			}
			if last.method != tt.method || last.path != tt.path {
				t.Errorf("requête %s %s ; attendu %s %s", last.method, last.path, tt.method, tt.path)
			}

			if tt.body == nil {
				if last.body != "" {
					t.Errorf("corps = %s ; attendu vide", last.body)
				}
				return
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(last.body), &got); err != nil {
				t.Fatalf("corps JSON invalide %q : %v", last.body, err)
			}
			if fmt.Sprint(got) != fmt.Sprint(tt.body) {
				t.Errorf("corps = %v ; attendu %v", got, tt.body)
			}
		})
	}
}
