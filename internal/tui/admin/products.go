package admin

import (
	"context"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yoyo77400/E-Commerce-Golang/internal/apiclient"
	"github.com/yoyo77400/E-Commerce-Golang/internal/money"
)

const productsTableHeight = 10

func newProductTable() table.Model {
	columns := []table.Column{
		{Title: "Référence", Width: 11},
		{Title: "Nom", Width: 24},
		{Title: "Catégorie", Width: 14},
		{Title: "Prix HT", Width: 11},
		{Title: "TVA", Width: 6},
		{Title: "Prix TTC", Width: 11},
	}
	styles := table.DefaultStyles()
	styles.Selected = styles.Selected.Foreground(lipgloss.Color("#FFA500")).Bold(true)

	return table.New(
		table.WithColumns(columns),
		table.WithHeight(productsTableHeight),
		table.WithFocused(true),
		table.WithStyles(styles),
	)
}

type productsResultMsg struct {
	products []apiclient.Product
	err      error
}

// Un filtre vide renvoie tout le catalogue
func (m *Model) openProducts() tea.Cmd {
	m.screen = screenProducts
	m.info = ""
	api := m.api
	return m.startLoading(func() tea.Msg {
		products, err := api.SearchProducts(context.Background(), apiclient.ProductFilter{})
		return productsResultMsg{products: products, err: err}
	})
}

func (m *Model) handleProducts(msg productsResultMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	m.err = msg.err
	m.products = msg.products

	rows := []table.Row{}
	for _, p := range m.products {
		rows = append(rows, table.Row{
			p.Reference, p.Name, p.Category,
			money.FormatEuros(p.PriceCents), money.FormatVAT(p.VATRateBP), money.FormatEuros(p.PriceTTCCents),
		})
	}
	m.productTable.SetRows(rows)
	return m, nil
}
