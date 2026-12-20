package store

import (
	"testing"
	"time"
)

func TestCanChangeOrderStatus(t *testing.T) {
	tests := []struct {
		from, to string
		want     bool
	}{
		{OrderPending, OrderPaid, true},
		{OrderPending, OrderCancelled, true},
		{OrderPending, OrderShipping, false}, // il faut d'abord payer
		{OrderPaid, OrderShipping, true},
		{OrderPaid, OrderCancelled, true},
		{OrderShipping, OrderDelivered, true},
		{OrderShipping, OrderCancelled, true},
		{OrderPaid, OrderDelivered, false},      // on ne saute pas l'expédition
		{OrderShipping, OrderPaid, false},       // pas de retour en arrière
		{OrderDelivered, OrderCancelled, false}, // livrée = définitive
		{OrderCancelled, OrderShipping, false},  // annulée = définitive
		{OrderPaid, "unknown", false},
	}
	for _, tt := range tests {
		if got := canChangeOrderStatus(tt.from, tt.to); got != tt.want {
			t.Errorf("canChangeOrderStatus(%q, %q) = %v ; attendu %v", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestOrderTotalTTCCents(t *testing.T) {
	order := Order{Items: []CartItem{
		{Quantity: 2, UnitPriceTTCCents: 1000},
		{Quantity: 1, UnitPriceTTCCents: 250},
	}}
	if got := order.TotalTTCCents(); got != 2250 {
		t.Errorf("TotalTTCCents() = %d ; attendu 2250", got)
	}
}

func TestPaymentInputValidate(t *testing.T) {
	future := time.Now().AddDate(1, 0, 0).Format("01/06")
	past := time.Now().AddDate(-1, 0, 0).Format("01/06")

	tests := []struct {
		name    string
		input   PaymentInput
		wantErr bool
	}{
		{"valide", PaymentInput{"4242424242424242", future, "123"}, false},
		{"carte trop courte", PaymentInput{"424242424242424", future, "123"}, true},
		{"carte avec lettres", PaymentInput{"4242abcd42424242", future, "123"}, true},
		{"date mal formée", PaymentInput{"4242424242424242", "2030-01", "123"}, true},
		{"carte expirée", PaymentInput{"4242424242424242", past, "123"}, true},
		{"cvc invalide", PaymentInput{"4242424242424242", future, "12"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.input.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() erreur = %v ; erreur attendue = %v", err, tt.wantErr)
			}
		})
	}
}

func TestOrderInputValidate(t *testing.T) {
	item := AddCartItemInput{ProductReference: "PDT-ABCDEF", Quantity: 2}
	tests := []struct {
		name    string
		input   OrderInput
		wantErr bool
	}{
		{"valide", OrderInput{CustomerEmail: "a@b.fr", Items: []AddCartItemInput{item}}, false},
		{"email vide", OrderInput{Items: []AddCartItemInput{item}}, true},
		{"aucun produit", OrderInput{CustomerEmail: "a@b.fr"}, true},
		{"quantité invalide", OrderInput{CustomerEmail: "a@b.fr", Items: []AddCartItemInput{{ProductReference: "PDT-ABCDEF"}}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.input.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() erreur = %v ; erreur attendue = %v", err, tt.wantErr)
			}
		})
	}
}
