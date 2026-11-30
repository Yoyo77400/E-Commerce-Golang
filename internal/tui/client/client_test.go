package client

import (
	"strings"
	"testing"

	"github.com/yoyo77400/E-Commerce-Golang/internal/apiclient"
)

func TestMoveCursor(t *testing.T) {
	tests := []struct {
		cursor, step, total, want int
	}{
		{0, 1, 3, 1},
		{2, 1, 3, 0},  // après le dernier : retour au premier
		{0, -1, 3, 2}, // avant le premier : retour au dernier
	}
	for _, tt := range tests {
		if got := moveCursor(tt.cursor, tt.step, tt.total); got != tt.want {
			t.Errorf("moveCursor(%d, %d, %d) = %d ; attendu %d", tt.cursor, tt.step, tt.total, got, tt.want)
		}
	}
}

func TestOptionalEuros(t *testing.T) {
	if got, err := optionalEuros("  "); got != nil || err != nil {
		t.Errorf("saisie vide = %v, %v ; attendu nil, nil", got, err)
	}
	if got, err := optionalEuros("0"); err != nil || got == nil || *got != 0 {
		t.Errorf("optionalEuros(\"0\") = %v, %v ; attendu 0 (et non nil)", got, err)
	}
	if got, err := optionalEuros("12,50"); err != nil || got == nil || *got != 1250 {
		t.Errorf("optionalEuros(\"12,50\") = %v, %v ; attendu 1250", got, err)
	}
	if _, err := optionalEuros("abc"); err == nil {
		t.Error("optionalEuros(\"abc\") : erreur attendue")
	}
}

func TestSearchInputsToFilter(t *testing.T) {
	filter, err := searchInputs{query: " stylo ", category: " Bureau ", minPrice: "1", maxTTC: "9,99"}.toFilter()
	if err != nil {
		t.Fatalf("toFilter erreur = %v", err)
	}
	if filter.Query != "stylo" || filter.Category != "Bureau" {
		t.Errorf("texte non nettoyé : %+v", filter)
	}
	if filter.MinPrice == nil || *filter.MinPrice != 100 || filter.MaxTTC == nil || *filter.MaxTTC != 999 {
		t.Errorf("prix mal convertis : %+v", filter)
	}
	if filter.MaxPrice != nil || filter.MinTTC != nil {
		t.Errorf("prix vides non ignorés : %+v", filter)
	}

	if _, err := (searchInputs{maxPrice: "abc"}).toFilter(); err == nil {
		t.Error("prix invalide : erreur attendue")
	}
}

func TestSearchInputsSummary(t *testing.T) {
	if got := (searchInputs{}).summary(); got != "" {
		t.Errorf("summary sans filtre = %q ; attendu vide", got)
	}
	got := searchInputs{category: "Bureau", maxTTC: "10"}.summary()
	if want := "catégorie Bureau • TTC ≤ 10 €"; got != want {
		t.Errorf("summary = %q ; attendu %q", got, want)
	}
}

func TestFormatItemLine(t *testing.T) {
	line := formatItemLine(apiclient.CartItem{Name: "Stylo", Quantity: 3, UnitPriceTTCCents: 150})
	for _, want := range []string{"Stylo", "x3", "4,50 €"} {
		if !strings.Contains(line, want) {
			t.Errorf("formatItemLine = %q ; doit contenir %q", line, want)
		}
	}
}

func TestOrderDetails(t *testing.T) {
	reason := "rupture de stock"
	order := apiclient.Order{
		Items:         []apiclient.CartItem{{Name: "Stylo", Quantity: 2, UnitPriceTTCCents: 150}},
		TotalTTCCents: 300,
		CancelReason:  &reason,
	}

	order.Status = "paid"
	if got := orderDetails(order); !strings.Contains(got, "3,00 €") || strings.Contains(got, reason) {
		t.Errorf("commande payée : %q ; attendu le total sans motif", got)
	}
	order.Status = "cancelled"
	if got := orderDetails(order); !strings.Contains(got, reason) {
		t.Errorf("commande annulée : %q ; attendu le motif", got)
	}
}
