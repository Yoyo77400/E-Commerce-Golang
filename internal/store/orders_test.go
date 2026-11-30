package store

import "testing"

func TestCanChangeOrderStatus(t *testing.T) {
	tests := []struct {
		from, to string
		want     bool
	}{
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
