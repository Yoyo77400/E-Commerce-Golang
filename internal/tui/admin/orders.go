package admin

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/yoyo77400/E-Commerce-Golang/internal/apiclient"
	"github.com/yoyo77400/E-Commerce-Golang/internal/money"
)

const (
	ordersTableHeight = 10
	orderDateLayout   = "02/01/2006 15:04"
)

// Mêmes libellés que la TUI client (tui/client/orders.go)
var statusLabels = map[string]string{
	"paid":      "Payée",
	"shipping":  "En cours de livraison",
	"delivered": "Livrée",
	"cancelled": "Annulée",
}

func newOrderTable() table.Model {
	columns := []table.Column{
		{Title: "Référence", Width: 11},
		{Title: "Date", Width: 16},
		{Title: "Client", Width: 26},
		{Title: "Statut", Width: 22},
		{Title: "Total TTC", Width: 11},
	}
	styles := table.DefaultStyles()
	styles.Selected = styles.Selected.Foreground(lipgloss.Color("#FFA500")).Bold(true)

	return table.New(
		table.WithColumns(columns),
		table.WithHeight(ordersTableHeight),
		table.WithWidth(tableWidth(columns, styles)),
		table.WithFocused(true),
		table.WithStyles(styles),
	)
}

type ordersResultMsg struct {
	orders []apiclient.Order
	err    error
}

func (m *Model) openOrders() tea.Cmd {
	m.screen = screenOrders
	m.info = ""
	api := m.api
	return m.startLoading(func() tea.Msg {
		orders, err := api.ListAllOrders(context.Background())
		return ordersResultMsg{orders: orders, err: err}
	})
}

func (m *Model) handleOrders(msg ordersResultMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	m.err = msg.err
	m.orders = msg.orders

	rows := []table.Row{}
	for _, o := range m.orders {
		rows = append(rows, table.Row{
			o.Reference, o.CreatedAt.Local().Format(orderDateLayout), o.CustomerEmail,
			statusLabels[o.Status], money.FormatEuros(o.TotalTTCCents),
		})
	}
	m.orderTable.SetRows(rows)
	return m, nil
}

// Statuts envoyés au serveur (mêmes valeurs que store.Order*)
const (
	statusShipping  = "shipping"
	statusDelivered = "delivered"
	statusCancelled = "cancelled"
)

type orderActionMsg struct {
	info string
	err  error
}

// Le serveur refuse (409) une transition interdite, ex. livrer une commande non expédiée
func (m *Model) setOrderStatusCmd(reference, status, cancelReason string) tea.Cmd {
	api := m.api
	return func() tea.Msg {
		err := api.UpdateOrderStatus(context.Background(), reference, status, cancelReason)
		return orderActionMsg{info: reference + " : " + statusLabels[status] + ".", err: err}
	}
}

// L'annulation passe par un formulaire : le motif est obligatoire
func (m *Model) openCancelOrder(reference string) tea.Cmd {
	m.cancelReason = ""
	submit := func() tea.Cmd { return m.setOrderStatusCmd(reference, statusCancelled, m.cancelReason) }
	return m.openForm("Annuler "+reference, screenOrders, submit,
		huh.NewInput().Title("Motif d'annulation").Value(&m.cancelReason).Validate(huh.ValidateNotEmpty()),
	)
}

// Succès : on recharge la liste. Erreur : on l'affiche sur la liste, sans recharger.
func (m *Model) handleOrderAction(msg orderActionMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.loading = false
		m.err = msg.err
		m.screen = screenOrders
		return m, nil
	}
	cmd := m.openOrders()
	m.info = msg.info
	return m, cmd
}

func (m *Model) updateOrders(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.loading {
		return m, nil
	}
	key, isKey := msg.(tea.KeyPressMsg)
	if isKey && key.String() == "esc" {
		m.screen = screenMenu
		m.cursor = 0
		m.err, m.info = nil, ""
		return m, nil
	}
	if isKey && len(m.orders) > 0 {
		reference := m.orders[m.orderTable.Cursor()].Reference
		switch key.String() {
		case "x":
			m.info = ""
			return m, m.startLoading(m.setOrderStatusCmd(reference, statusShipping, ""))
		case "l":
			m.info = ""
			return m, m.startLoading(m.setOrderStatusCmd(reference, statusDelivered, ""))
		case "a":
			m.info = ""
			return m, m.openCancelOrder(reference)
		}
	}

	var cmd tea.Cmd
	m.orderTable, cmd = m.orderTable.Update(msg)
	return m, cmd
}

func (m *Model) viewOrders() string {
	s := titleStyle.Render("Commandes") + "\n"
	if m.loading {
		return s + m.spinner.View() + " Chargement…"
	}
	s += m.orderTable.View() + "\n"
	s += fmt.Sprintf("%d commande(s)\n", len(m.orders))
	if len(m.orders) > 0 {
		s += orderDetail(m.orders[m.orderTable.Cursor()])
	}
	s += m.renderMessages()
	return s + helpStyle.Render("↑/↓ naviguer • x expédier • l livrer • a annuler • échap menu")
}

// Produits de la commande sélectionnée, et motif si elle est annulée
func orderDetail(o apiclient.Order) string {
	s := "\n" + selectedStyle.Render(o.Reference) + "\n"
	for _, item := range o.Items {
		subtotal := item.UnitPriceTTCCents * int64(item.Quantity)
		s += fmt.Sprintf("  %-26s x%-3d %12s\n", item.Name, item.Quantity, money.FormatEuros(subtotal))
	}
	if o.CancelReason != nil {
		s += errorStyle.Render("Motif d'annulation : "+*o.CancelReason) + "\n"
	}
	return s
}
