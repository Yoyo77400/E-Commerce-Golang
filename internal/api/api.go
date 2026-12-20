package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/yoyo77400/E-Commerce-Golang/internal/store"
)

type API struct {
	store *store.Store
}

func Register(mux *http.ServeMux, st *store.Store) {
	a := &API{store: st}

	// Authentification (sans être connecté)
	mux.HandleFunc("POST /auth/register", a.register)
	mux.HandleFunc("POST /auth/confirm", a.confirm)
	mux.HandleFunc("POST /auth/login", a.login)
	mux.HandleFunc("POST /auth/password/forgot", a.forgotPassword)
	mux.HandleFunc("POST /auth/password/reset", a.resetPassword)

	// Utilisateur connecté
	mux.HandleFunc("POST /auth/logout", a.requireUser(a.logout))
	mux.HandleFunc("GET /me", a.requireUser(a.me))

	// Panier de l'utilisateur connecté
	mux.HandleFunc("GET /cart", a.requireUser(a.getCart))
	mux.HandleFunc("POST /cart/items", a.requireUser(a.addCartItem))
	mux.HandleFunc("PATCH /cart/items/{reference}", a.requireUser(a.updateCartItem))
	mux.HandleFunc("DELETE /cart/items/{reference}", a.requireUser(a.removeCartItem))
	mux.HandleFunc("POST /cart/pay", a.requireUser(a.payCart))

	// Commandes de l'utilisateur connecté
	mux.HandleFunc("GET /orders", a.requireUser(a.listOrders))

	mux.HandleFunc("GET /products", a.listProducts)
	mux.HandleFunc("GET /products/{reference}", a.getProduct)

	// Administration (admin connecté)
	mux.HandleFunc("POST /admin/products", a.requireAdmin(a.createProduct))
	mux.HandleFunc("PUT /admin/products/{reference}", a.requireAdmin(a.updateProduct))
	mux.HandleFunc("DELETE /admin/products/{reference}", a.requireAdmin(a.deleteProduct))
	mux.HandleFunc("GET /admin/orders", a.requireAdmin(a.listAllOrders))
	mux.HandleFunc("POST /admin/orders", a.requireAdmin(a.createOrder))
	mux.HandleFunc("PATCH /admin/orders/{reference}", a.requireAdmin(a.updateOrderStatus))
	mux.HandleFunc("GET /admin/users", a.requireAdmin(a.listUsers))
	mux.HandleFunc("GET /admin/users/{id}", a.requireAdmin(a.getUser))
	mux.HandleFunc("POST /admin/users", a.requireAdmin(a.createUser))
	mux.HandleFunc("PATCH /admin/users/{id}", a.requireAdmin(a.updateUser))
	mux.HandleFunc("DELETE /admin/users/{id}", a.requireAdmin(a.deleteUser))
	mux.HandleFunc("POST /admin/users/{id}/confirm", a.requireAdmin(a.confirmUser))
}

// Handler qui reçoit en plus l'utilisateur connecté
type userHandler func(w http.ResponseWriter, r *http.Request, user store.User)

// Middleware : lit le jeton dans "Authorization: Bearer <jeton>", retrouve l'utilisateur,
// puis appelle le handler. Sinon répond 401.
func (a *API) requireUser(next userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "missing token")
			return
		}
		user, err := a.store.UserBySession(r.Context(), token)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid or expired session")
			return
		}
		if err != nil {
			writeInternalError(w, err)
			return
		}
		next(w, r, user)
	}
}

// Middleware : comme requireUser, mais refuse (403) si l'utilisateur n'est pas admin
func (a *API) requireAdmin(next userHandler) http.HandlerFunc {
	return a.requireUser(func(w http.ResponseWriter, r *http.Request, user store.User) {
		if user.Role != "admin" {
			writeError(w, http.StatusForbidden, "admin only")
			return
		}
		next(w, r, user)
	})
}

func bearerToken(r *http.Request) (string, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return token, ok && token != ""
}

// Décode le corps JSON de la requête dans v. Répond 400 et renvoie false si invalide.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// writeInternalError logge la cause réelle et ne renvoie au client qu'un message générique.
func writeInternalError(w http.ResponseWriter, err error) {
	log.Printf("internal error: %v", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}
