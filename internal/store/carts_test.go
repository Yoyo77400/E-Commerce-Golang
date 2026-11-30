package store

import "testing"

func TestValidateQuantity(t *testing.T) {
	tests := []struct {
		quantity int
		wantErr  bool
	}{
		{0, true},
		{1, false},
		{MaxItemQuantity, false},
		{MaxItemQuantity + 1, true},
	}
	for _, tt := range tests {
		if err := ValidateQuantity(tt.quantity); (err != nil) != tt.wantErr {
			t.Errorf("ValidateQuantity(%d) erreur = %v ; erreur attendue = %v", tt.quantity, err, tt.wantErr)
		}
	}
}

func TestAddCartItemInputValidate(t *testing.T) {
	tests := []struct {
		name    string
		input   AddCartItemInput
		wantErr bool
	}{
		{"valide", AddCartItemInput{ProductReference: "PDT-ABCDEF", Quantity: 2}, false},
		{"référence vide", AddCartItemInput{Quantity: 2}, true},
		{"quantité invalide", AddCartItemInput{ProductReference: "PDT-ABCDEF", Quantity: 0}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.input.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() erreur = %v ; erreur attendue = %v", err, tt.wantErr)
			}
		})
	}
}

func TestCartTotalTTCCents(t *testing.T) {
	tests := []struct {
		name  string
		items []CartItem
		want  int64
	}{
		{"panier vide", nil, 0},
		{"une ligne", []CartItem{{Quantity: 3, UnitPriceTTCCents: 1200}}, 3600},
		{"plusieurs lignes", []CartItem{
			{Quantity: 2, UnitPriceTTCCents: 1999},
			{Quantity: 1, UnitPriceTTCCents: 500},
		}, 4498},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Cart{Items: tt.items}).TotalTTCCents(); got != tt.want {
				t.Errorf("TotalTTCCents() = %d ; attendu %d", got, tt.want)
			}
		})
	}
}
