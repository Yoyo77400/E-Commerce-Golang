package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"time"
)

var (
	cardNumberPattern = regexp.MustCompile(`^[0-9]{16}$`)
	cvcPattern        = regexp.MustCompile(`^[0-9]{3}$`)
)

// Statuts d'une commande (même liste que le CHECK de schema.sql)
const (
	OrderPending   = "pending"
	OrderPaid      = "paid"
	OrderShipping  = "shipping"
	OrderDelivered = "delivered"
	OrderCancelled = "cancelled"
)

// Changements de statut autorisés pour l'admin.
// delivered et cancelled n'ont pas d'entrée : ce sont des statuts définitifs.
var orderTransitions = map[string][]string{
	OrderPending:  {OrderPaid, OrderCancelled},
	OrderPaid:     {OrderShipping, OrderCancelled},
	OrderShipping: {OrderDelivered, OrderCancelled},
}

func canChangeOrderStatus(from, to string) bool {
	for _, allowed := range orderTransitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

type Order struct {
	Reference     string     `json:"reference"`
	Status        string     `json:"status"`
	CancelReason  *string    `json:"cancel_reason"`
	CreatedAt     time.Time  `json:"created_at"`
	CustomerEmail string     `json:"customer_email"`
	Items         []CartItem `json:"items"`
}

func (o Order) TotalTTCCents() int64 {
	return Cart{Items: o.Items}.TotalTTCCents()
}

// Informations bancaires saisies pour payer le panier
type PaymentInput struct {
	CardNumber string `json:"card_number"`
	Expiry     string `json:"expiry"` // MM/AA
	CVC        string `json:"cvc"`
}

func (in PaymentInput) Validate() error {
	if !cardNumberPattern.MatchString(in.CardNumber) {
		return errors.New("le numéro de carte doit contenir 16 chiffres")
	}
	expiry, err := time.Parse("01/06", in.Expiry)
	if err != nil {
		return errors.New("la date d'expiration doit être au format MM/AA")
	}
	// La carte reste valable jusqu'à la fin de son mois d'expiration.
	if !time.Now().Before(expiry.AddDate(0, 1, 0)) {
		return errors.New("la carte est expirée")
	}
	if !cvcPattern.MatchString(in.CVC) {
		return errors.New("le CVC doit contenir 3 chiffres")
	}
	return nil
}

// Paie le panier ouvert de l'utilisateur : crée une commande payée contenant ses produits
// (prix et TVA figés au moment du paiement), puis clôture le panier. Renvoie la référence de la commande.
// ErrNotFound si l'utilisateur n'a pas de panier ouvert ou si son panier est vide.
func (s *Store) PayCart(ctx context.Context, userID int64, in PaymentInput) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin payment: %w", err)
	}
	defer tx.Rollback()

	// FOR UPDATE : un second paiement simultané du même panier attend la fin de celui-ci,
	// puis ne le trouve plus ouvert.
	var cartID int64
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM carts WHERE user_id = $1 AND status = 'open' FOR UPDATE`, userID,
	).Scan(&cartID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("lock cart: %w", err)
	}

	reference := GenerateUniqueReferenceID(PrefixOrder)
	var orderID int64
	err = tx.QueryRowContext(ctx,
		`INSERT INTO orders (reference, user_id, cart_id, status, card_last4, paid_at)
		VALUES ($1, $2, $3, 'paid', $4, now())
		RETURNING id`,
		reference, userID, cartID, in.CardNumber[len(in.CardNumber)-4:],
	).Scan(&orderID)
	if err != nil {
		return "", fmt.Errorf("create order: %w", err)
	}

	result, err := tx.ExecContext(ctx,
		`INSERT INTO order_items (order_id, product_id, quantity, unit_price_cents, vat_rate_bp)
		SELECT $1, p.id, ci.quantity, p.price_cents, p.vat_rate_bp
		FROM cart_items ci
		JOIN products p ON p.id = ci.product_id
		WHERE ci.cart_id = $2`,
		orderID, cartID,
	)
	if err != nil {
		return "", fmt.Errorf("copy cart items: %w", err)
	}

	copied, err := result.RowsAffected()
	if err != nil {
		return "", fmt.Errorf("count copied items: %w", err)
	}
	if copied == 0 {
		return "", ErrNotFound
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE carts SET status = 'paid', updated_at = now() WHERE id = $1`, cartID,
	); err != nil {
		return "", fmt.Errorf("close cart: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit payment: %w", err)
	}
	return reference, nil
}

// Commande créée par un admin pour le compte d'un client
type OrderInput struct {
	CustomerEmail string             `json:"customer_email"`
	Items         []AddCartItemInput `json:"items"`
}

func (in OrderInput) Validate() error {
	if in.CustomerEmail == "" {
		return errors.New("l'email du client est obligatoire")
	}
	if len(in.Items) == 0 {
		return errors.New("la commande doit contenir au moins un produit")
	}
	for _, item := range in.Items {
		if err := item.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Crée une commande en attente pour un client, sans passer par un panier.
// Les prix et la TVA sont figés comme pour un paiement. Renvoie la référence de la commande.
// ErrNotFound si le client ou l'un des produits n'existe pas.
func (s *Store) CreateOrder(ctx context.Context, in OrderInput) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin order: %w", err)
	}
	defer tx.Rollback()

	var userID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE email = $1`, in.CustomerEmail).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("find customer: %w", err)
	}

	reference := GenerateUniqueReferenceID(PrefixOrder)
	var orderID int64
	err = tx.QueryRowContext(ctx,
		`INSERT INTO orders (reference, user_id, status) VALUES ($1, $2, 'pending') RETURNING id`,
		reference, userID,
	).Scan(&orderID)
	if err != nil {
		return "", fmt.Errorf("create order: %w", err)
	}

	for _, item := range in.Items {
		// INSERT ... SELECT : 0 ligne si le produit n'existe pas.
		// ON CONFLICT : le même produit cité deux fois, on additionne les quantités.
		result, err := tx.ExecContext(ctx,
			`INSERT INTO order_items (order_id, product_id, quantity, unit_price_cents, vat_rate_bp)
			SELECT $1, p.id, $3, p.price_cents, p.vat_rate_bp
			FROM products p
			WHERE p.reference = $2
			ON CONFLICT (order_id, product_id)
			DO UPDATE SET quantity = order_items.quantity + EXCLUDED.quantity`,
			orderID, item.ProductReference, item.Quantity,
		)
		if err != nil {
			return "", fmt.Errorf("add order item: %w", err)
		}
		added, err := result.RowsAffected()
		if err != nil {
			return "", fmt.Errorf("count order items: %w", err)
		}
		if added == 0 {
			return "", ErrNotFound
		}
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit order: %w", err)
	}
	return reference, nil
}

// Commandes de la plus récente à la plus ancienne : celles d'un utilisateur,
// ou toutes si userID est nil (vue admin).
// Le prix TTC est recalculé à partir du prix et de la TVA figés au paiement.
func (s *Store) ListOrders(ctx context.Context, userID *int64) ([]Order, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT o.reference, o.status, o.cancel_reason, o.created_at, u.email,
			p.reference, p.name, oi.quantity,
			(oi.unit_price_cents * (10000 + oi.vat_rate_bp) + 5000) / 10000
		FROM orders o
		JOIN users u ON u.id = o.user_id
		JOIN order_items oi ON oi.order_id = o.id
		JOIN products p ON p.id = oi.product_id
		WHERE ($1::bigint IS NULL OR o.user_id = $1)
		ORDER BY o.created_at DESC, o.id DESC, p.reference`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	orders := []Order{}
	for rows.Next() {
		var o Order
		var item CartItem
		err := rows.Scan(&o.Reference, &o.Status, &o.CancelReason, &o.CreatedAt, &o.CustomerEmail,
			&item.ProductReference, &item.Name, &item.Quantity, &item.UnitPriceTTCCents)
		if err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		// Les lignes d'une même commande se suivent : on les regroupe.
		if n := len(orders); n > 0 && orders[n-1].Reference == o.Reference {
			orders[n-1].Items = append(orders[n-1].Items, item)
			continue
		}
		o.Items = []CartItem{item}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return orders, nil
}

// Renvoyée quand la transition demandée n'est pas dans orderTransitions
var ErrInvalidStatusChange = errors.New("cannot change order status")

// Change le statut d'une commande si la transition est autorisée.
// cancelReason n'est enregistré que pour une annulation (ignoré sinon).
func (s *Store) UpdateOrderStatus(ctx context.Context, reference, status, cancelReason string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin status update: %w", err)
	}
	defer tx.Rollback()

	// FOR UPDATE : deux admins ne peuvent pas changer le statut de la même commande en même temps.
	var current string
	err = tx.QueryRowContext(ctx,
		`SELECT status FROM orders WHERE reference = $1 FOR UPDATE`, reference,
	).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock order %s: %w", reference, err)
	}
	if !canChangeOrderStatus(current, status) {
		return fmt.Errorf("%w from %s to %s", ErrInvalidStatusChange, current, status)
	}

	var reason *string // NULL en base, sauf pour une annulation
	if status == OrderCancelled {
		reason = &cancelReason
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE orders SET status = $2, cancel_reason = $3 WHERE reference = $1`,
		reference, status, reason,
	); err != nil {
		return fmt.Errorf("update order %s: %w", reference, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit status update: %w", err)
	}
	return nil
}
