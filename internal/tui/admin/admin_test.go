package admin

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yoyo77400/E-Commerce-Golang/internal/apiclient"
)

func TestMoveCursor(t *testing.T) {
	tests := []struct {
		cursor, step, total, want int
	}{
		{1, 1, 4, 2},
		{3, 1, 4, 0},
		{0, -1, 4, 3},
	}
	for _, tt := range tests {
		if got := moveCursor(tt.cursor, tt.step, tt.total); got != tt.want {
			t.Errorf("moveCursor(%d, %d, %d) = %d ; attendu %d", tt.cursor, tt.step, tt.total, got, tt.want)
		}
	}
}

func TestProductInputsToAPI(t *testing.T) {
	got := productInputs{name: " Stylo ", description: " Bleu ", category: " Bureau ", price: "19,99", vat: "5,5"}.toAPI()
	want := apiclient.ProductInput{Name: "Stylo", Description: "Bleu", Category: "Bureau", PriceCents: 1999, VATRateBP: 550}
	if got != want {
		t.Errorf("toAPI() = %+v ; attendu %+v", got, want)
	}
}

func TestOrderDetail(t *testing.T) {
	order := apiclient.Order{
		Reference: "CMD-ABCDEF",
		Items:     []apiclient.CartItem{{Name: "Stylo", Quantity: 2, UnitPriceTTCCents: 150}},
	}
	got := orderDetail(order)
	for _, want := range []string{"CMD-ABCDEF", "Stylo", "3,00 €"} {
		if !strings.Contains(got, want) {
			t.Errorf("orderDetail = %q ; doit contenir %q", got, want)
		}
	}
	if strings.Contains(got, "Motif") {
		t.Errorf("motif affiché pour une commande non annulée : %q", got)
	}

	reason := "rupture de stock"
	order.CancelReason = &reason
	if got := orderDetail(order); !strings.Contains(got, reason) {
		t.Errorf("orderDetail = %q ; doit contenir le motif", got)
	}
}

// Un compte valide mais non admin est refusé et sa session est refermée.
func TestLoginRejectsNonAdmin(t *testing.T) {
	loggedOut := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/login":
			io.WriteString(w, `{"token":"abc","user":{"id":2,"email":"client@b.fr","role":"customer"}}`)
		case "/auth/logout":
			loggedOut = true
			io.WriteString(w, `{"status":"logged out"}`)
		}
	}))
	defer srv.Close()

	api := apiclient.New(srv.URL)
	m := New(api)
	m.email, m.password = "client@b.fr", "motdepasse"

	msg, ok := m.loginCmd()().(loginResultMsg)
	if !ok {
		t.Fatalf("message inattendu %T", msg)
	}
	if !errors.Is(msg.err, errNotAdmin) {
		t.Errorf("erreur = %v ; attendu errNotAdmin", msg.err)
	}
	if !loggedOut || api.Token() != "" {
		t.Errorf("session non refermée (logout appelé : %v, jeton : %q)", loggedOut, api.Token())
	}
}

func TestLoginAcceptsAdmin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"token":"abc","user":{"id":1,"email":"admin@b.fr","role":"admin"}}`)
	}))
	defer srv.Close()

	m := New(apiclient.New(srv.URL))
	msg := m.loginCmd()().(loginResultMsg)
	if msg.err != nil || msg.resp.User.Role != roleAdmin {
		t.Errorf("loginCmd = %+v ; attendu un admin connecté sans erreur", msg)
	}
}

func TestParseOrderItems(t *testing.T) {
	got, err := parseOrderItems("PDT-ABCDEF:2, PDT-GHIJKL")
	if err != nil {
		t.Fatalf("erreur inattendue : %v", err)
	}
	want := []apiclient.OrderItemInput{
		{ProductReference: "PDT-ABCDEF", Quantity: 2},
		{ProductReference: "PDT-GHIJKL", Quantity: 1},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("parseOrderItems = %v ; attendu %v", got, want)
	}

	for _, input := range []string{"", " , ", "PDT-ABCDEF:0", "PDT-ABCDEF:abc"} {
		if _, err := parseOrderItems(input); err == nil {
			t.Errorf("parseOrderItems(%q) : une erreur était attendue", input)
		}
	}
}
