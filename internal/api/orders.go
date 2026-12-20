package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/yoyo77400/E-Commerce-Golang/internal/store"
)

type orderResponse struct {
	Reference     string           `json:"reference"`
	Status        string           `json:"status"`
	CancelReason  *string          `json:"cancel_reason"`
	CreatedAt     time.Time        `json:"created_at"`
	CustomerEmail string           `json:"customer_email"`
	Items         []store.CartItem `json:"items"`
	TotalTTCCents int64            `json:"total_ttc_cents"`
}

// Réponse commune au client et à l'admin : les commandes avec leur total TTC
func writeOrders(w http.ResponseWriter, orders []store.Order) {
	response := make([]orderResponse, len(orders))
	for i, o := range orders {
		response[i] = orderResponse{
			Reference:     o.Reference,
			Status:        o.Status,
			CancelReason:  o.CancelReason,
			CreatedAt:     o.CreatedAt,
			CustomerEmail: o.CustomerEmail,
			Items:         o.Items,
			TotalTTCCents: o.TotalTTCCents(),
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// GET /orders : les commandes de l'utilisateur connecté.
func (a *API) listOrders(w http.ResponseWriter, r *http.Request, user store.User) {
	orders, err := a.store.ListOrders(r.Context(), &user.ID)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	writeOrders(w, orders)
}

// GET /admin/orders : toutes les commandes, avec l'email du client.
func (a *API) listAllOrders(w http.ResponseWriter, r *http.Request, _ store.User) {
	orders, err := a.store.ListOrders(r.Context(), nil)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	writeOrders(w, orders)
}

// POST /admin/orders {"customer_email", "items": [{"product_reference", "quantity"}]}
// Crée une commande en attente pour le compte d'un client et renvoie sa référence.
func (a *API) createOrder(w http.ResponseWriter, r *http.Request, _ store.User) {
	var in store.OrderInput
	if !readJSON(w, r, &in) {
		return
	}
	in.CustomerEmail = normalizeEmail(in.CustomerEmail)
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	reference, err := a.store.CreateOrder(r.Context(), in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "customer or product not found")
		return
	}
	if err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"reference": reference})
}

// PATCH /admin/orders/{reference} {"status", "cancel_reason"}
// Le motif n'est obligatoire (et enregistré) que pour une annulation.
func (a *API) updateOrderStatus(w http.ResponseWriter, r *http.Request, _ store.User) {
	var in struct {
		Status       string `json:"status"`
		CancelReason string `json:"cancel_reason"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.CancelReason = strings.TrimSpace(in.CancelReason)
	if in.Status == store.OrderCancelled && in.CancelReason == "" {
		writeError(w, http.StatusBadRequest, "cancel_reason is required to cancel an order")
		return
	}

	reference := r.PathValue("reference")
	err := a.store.UpdateOrderStatus(r.Context(), reference, in.Status, in.CancelReason)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "order not found")
	case errors.Is(err, store.ErrInvalidStatusChange):
		writeError(w, http.StatusConflict, err.Error())
	case err != nil:
		writeInternalError(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"reference": reference, "status": in.Status})
	}
}
