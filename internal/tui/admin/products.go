package admin

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/yoyo77400/E-Commerce-Golang/internal/apiclient"
)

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
	return m, nil
}
