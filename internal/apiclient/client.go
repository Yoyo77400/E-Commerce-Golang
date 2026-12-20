package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const requestTimeOut = 10 * time.Second

type Client struct {
	baseURL string
	http    *http.Client

	mu    sync.RWMutex
	token string
}

func New(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: requestTimeOut},
	}
}

// Utilisation de la fonction Lock en écriture pour ne permettre qu'une écriture en simultané sur le token. Defer avec unlock assure le déblocage en fin de fonction.
func (c *Client) SetToken(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = token
}

// Utilisation de la fonction RLock en lecture. Le token est vérouillé le temps de la lecture, mais est peut être lu plusieurs fois en simultané
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("api: unexpected status %d", e.StatusCode)
	}
	return e.Message
}

func IsUnauthorized(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnauthorized
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("apiclient: encode body %w", err)
		}
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, payload)
	if err != nil {
		return fmt.Errorf("apiclient: build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token := c.Token(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("apiclient: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusBadRequest {
		var apiErr errorResponse
		_ = json.NewDecoder(resp.Body).Decode(&apiErr)
		return &APIError{StatusCode: resp.StatusCode, Message: apiErr.Error}
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("apiclient: decode response: %w", err)
	}
	return nil
}

// --- authentification ---

func (c *Client) Register(ctx context.Context, email, password string) (User, error) {
	var user User
	err := c.do(ctx, http.MethodPost, "/auth/register",
		map[string]string{"email": email, "password": password}, &user)
	return user, err
}

func (c *Client) Confirm(ctx context.Context, code string) error {
	return c.do(ctx, http.MethodPost, "/auth/confirm",
		map[string]string{"code": code}, nil)
}

func (c *Client) Login(ctx context.Context, email, password string) (LoginResponse, error) {
	var out LoginResponse
	err := c.do(ctx, http.MethodPost, "/auth/login",
		map[string]string{"email": email, "password": password}, &out)
	if err != nil {
		return LoginResponse{}, err
	}
	c.SetToken(out.Token)
	return out, nil
}

func (c *Client) Logout(ctx context.Context) error {
	err := c.do(ctx, http.MethodPost, "/auth/logout", nil, nil)
	c.SetToken("")
	return err
}

func (c *Client) ForgotPassword(ctx context.Context, email string) error {
	return c.do(ctx, http.MethodPost, "/auth/password/forgot",
		map[string]string{"email": email}, nil)
}

func (c *Client) ResetPassword(ctx context.Context, code, password string) error {
	return c.do(ctx, http.MethodPost, "/auth/password/reset",
		map[string]string{"code": code, "password": password}, nil)
}

// --- catalogue ---

// Filtres de GET /products. Prix en centimes ; une chaîne vide ou un prix nil est ignoré.
type ProductFilter struct {
	Query    string
	Category string
	MinPrice *int64
	MaxPrice *int64
	MinTTC   *int64
	MaxTTC   *int64
}

func (f ProductFilter) Values() url.Values {
	values := url.Values{}
	if f.Query != "" {
		values.Set("q", f.Query)
	}
	if f.Category != "" {
		values.Set("category", f.Category)
	}
	if f.MinPrice != nil {
		values.Set("min_price", fmt.Sprint(*f.MinPrice))
	}
	if f.MaxPrice != nil {
		values.Set("max_price", fmt.Sprint(*f.MaxPrice))
	}
	if f.MinTTC != nil {
		values.Set("min_ttc", fmt.Sprint(*f.MinTTC))
	}
	if f.MaxTTC != nil {
		values.Set("max_ttc", fmt.Sprint(*f.MaxTTC))
	}
	return values
}

func (c *Client) SearchProducts(ctx context.Context, filter ProductFilter) ([]Product, error) {
	var products []Product
	err := c.do(ctx, http.MethodGet, "/products?"+filter.Values().Encode(), nil, &products)
	return products, err
}

// --- panier (chaque route renvoie le panier complet à jour) ---

func (c *Client) GetCart(ctx context.Context) (Cart, error) {
	var cart Cart
	err := c.do(ctx, http.MethodGet, "/cart", nil, &cart)
	return cart, err
}

func (c *Client) AddCartItem(ctx context.Context, reference string, quantity int) (Cart, error) {
	var cart Cart
	err := c.do(ctx, http.MethodPost, "/cart/items",
		map[string]any{"product_reference": reference, "quantity": quantity}, &cart)
	return cart, err
}

func (c *Client) UpdateCartItem(ctx context.Context, reference string, quantity int) (Cart, error) {
	var cart Cart
	err := c.do(ctx, http.MethodPatch, "/cart/items/"+reference,
		map[string]int{"quantity": quantity}, &cart)
	return cart, err
}

func (c *Client) RemoveCartItem(ctx context.Context, reference string) (Cart, error) {
	var cart Cart
	err := c.do(ctx, http.MethodDelete, "/cart/items/"+reference, nil, &cart)
	return cart, err
}

// Paie le panier ouvert et renvoie la référence de la commande créée
func (c *Client) PayCart(ctx context.Context, cardNumber, expiry, cvc string) (string, error) {
	var order struct {
		Reference string `json:"reference"`
	}
	err := c.do(ctx, http.MethodPost, "/cart/pay",
		map[string]string{"card_number": cardNumber, "expiry": expiry, "cvc": cvc}, &order)
	return order.Reference, err
}

// --- commandes ---

func (c *Client) ListOrders(ctx context.Context) ([]Order, error) {
	var orders []Order
	err := c.do(ctx, http.MethodGet, "/orders", nil, &orders)
	return orders, err
}

// --- admin : utilisateurs (réservé au rôle admin) ---

func (c *Client) ListUsers(ctx context.Context) ([]User, error) {
	var users []User
	err := c.do(ctx, http.MethodGet, "/admin/users", nil, &users)
	return users, err
}

func (c *Client) CreateUser(ctx context.Context, email, password, role string, confirmed bool) (User, error) {
	var user User
	err := c.do(ctx, http.MethodPost, "/admin/users", map[string]any{
		"email": email, "password": password, "role": role, "confirmed": confirmed,
	}, &user)
	return user, err
}

func (c *Client) SetUserRole(ctx context.Context, id int64, role string) (User, error) {
	var user User
	err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/admin/users/%d", id),
		map[string]string{"role": role}, &user)
	return user, err
}

func (c *Client) ConfirmUser(ctx context.Context, id int64) (User, error) {
	var user User
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/admin/users/%d/confirm", id), nil, &user)
	return user, err
}

func (c *Client) DeleteUser(ctx context.Context, id int64) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/admin/users/%d", id), nil, nil)
}

// --- admin : produits (réservé au rôle admin) ---

func (c *Client) CreateProduct(ctx context.Context, in ProductInput) (Product, error) {
	var product Product
	err := c.do(ctx, http.MethodPost, "/admin/products", in, &product)
	return product, err
}

// Remplace tous les champs du produit (la référence ne change pas)
func (c *Client) UpdateProduct(ctx context.Context, reference string, in ProductInput) (Product, error) {
	var product Product
	err := c.do(ctx, http.MethodPut, "/admin/products/"+reference, in, &product)
	return product, err
}

func (c *Client) DeleteProduct(ctx context.Context, reference string) error {
	return c.do(ctx, http.MethodDelete, "/admin/products/"+reference, nil, nil)
}

// --- admin : commandes (réservé au rôle admin) ---

func (c *Client) ListAllOrders(ctx context.Context) ([]Order, error) {
	var orders []Order
	err := c.do(ctx, http.MethodGet, "/admin/orders", nil, &orders)
	return orders, err
}

// Crée une commande en attente pour le compte d'un client et renvoie sa référence.
func (c *Client) CreateOrder(ctx context.Context, customerEmail string, items []OrderItemInput) (string, error) {
	var out struct {
		Reference string `json:"reference"`
	}
	err := c.do(ctx, http.MethodPost, "/admin/orders",
		map[string]any{"customer_email": customerEmail, "items": items}, &out)
	return out.Reference, err
}

// Le serveur vérifie la transition (paid -> shipping -> delivered, ou cancelled).
// cancelReason est obligatoire pour une annulation, ignoré sinon.
func (c *Client) UpdateOrderStatus(ctx context.Context, reference, status, cancelReason string) error {
	return c.do(ctx, http.MethodPatch, "/admin/orders/"+reference,
		map[string]string{"status": status, "cancel_reason": cancelReason}, nil)
}
