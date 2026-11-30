package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/yoyo77400/E-Commerce-Golang/internal/store"
)

// GET /products?q=&category=&min_price=&max_price=&min_ttc=&max_ttc=
// Tous les filtres sont optionnels. Les prix sont en centimes.
func (a *API) listProducts(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filter := store.ProductFilter{
		Query:    strings.TrimSpace(query.Get("q")),
		Category: strings.TrimSpace(query.Get("category")),
	}

	var ok bool
	if filter.MinPrice, ok = readPriceParam(w, r, "min_price"); !ok {
		return
	}
	if filter.MaxPrice, ok = readPriceParam(w, r, "max_price"); !ok {
		return
	}
	if filter.MinTTC, ok = readPriceParam(w, r, "min_ttc"); !ok {
		return
	}
	if filter.MaxTTC, ok = readPriceParam(w, r, "max_ttc"); !ok {
		return
	}

	products, err := a.store.SearchProducts(r.Context(), filter)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, products)
}

// Lit un prix (en centimes) dans l'URL.
// Renvoie nil s'il est absent, et répond 400 (ok = false) s'il est invalide.
func readPriceParam(w http.ResponseWriter, r *http.Request, name string) (*int64, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return nil, true
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		writeError(w, http.StatusBadRequest, name+" must be a positive number of cents")
		return nil, false
	}
	return &value, true
}

func (a *API) getProduct(w http.ResponseWriter, r *http.Request) {
	product, err := a.store.GetProduct(r.Context(), r.PathValue("reference"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "product not found")
		return
	}
	if err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, product)
}

// Lit et valide le corps {"name", "description", "category", "price_cents", "vat_rate_bp"},
// commun à la création et à la modification. Répond 400 (ok = false) s'il est invalide.
func readProductInput(w http.ResponseWriter, r *http.Request) (store.ProductInput, bool) {
	var in store.ProductInput
	if !readJSON(w, r, &in) {
		return in, false
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.Category = strings.TrimSpace(in.Category)

	if in.Name == "" || in.Category == "" {
		writeError(w, http.StatusBadRequest, "name and category are required")
		return in, false
	}
	if in.PriceCents < 0 || in.VATRateBP < 0 {
		writeError(w, http.StatusBadRequest, "price_cents and vat_rate_bp must be positive")
		return in, false
	}
	if in.PriceCents > store.MaxPriceCents || in.VATRateBP > store.MaxVATRateBP {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("price_cents must not exceed %d and vat_rate_bp %d", store.MaxPriceCents, store.MaxVATRateBP))
		return in, false
	}
	return in, true
}

// POST /admin/products
func (a *API) createProduct(w http.ResponseWriter, r *http.Request, _ store.User) {
	in, ok := readProductInput(w, r)
	if !ok {
		return
	}
	product, err := a.store.CreateProduct(r.Context(), in)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, product)
}

// PUT /admin/products/{reference} : même corps que la création, remplace tous les champs
func (a *API) updateProduct(w http.ResponseWriter, r *http.Request, _ store.User) {
	in, ok := readProductInput(w, r)
	if !ok {
		return
	}
	product, err := a.store.UpdateProduct(r.Context(), r.PathValue("reference"), in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "product not found")
		return
	}
	if err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, product)
}

// DELETE /admin/products/{reference} : 409 si le produit est dans un panier ou une commande
func (a *API) deleteProduct(w http.ResponseWriter, r *http.Request, _ store.User) {
	err := a.store.DeleteProduct(r.Context(), r.PathValue("reference"))
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "product not found")
	case errors.Is(err, store.ErrInUse):
		writeError(w, http.StatusConflict, "product is used in a cart or an order")
	case err != nil:
		writeInternalError(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"status": "product deleted"})
	}
}
