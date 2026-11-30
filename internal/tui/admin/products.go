package admin

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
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
		table.WithWidth(tableWidth(columns, styles)),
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

// Champs du formulaire produit, tels que saisis (prix HT en euros, TVA en %)
type productInputs struct {
	name        string
	description string
	category    string
	price       string
	vat         string
}

// Conversion vers le corps de l'API. Les erreurs de conversion sont ignorées :
// le formulaire a déjà refusé toute saisie invalide (voir productFields).
func (in productInputs) toAPI() apiclient.ProductInput {
	price, _ := money.ParseEuros(in.price)
	vat, _ := money.ParseVAT(in.vat)
	return apiclient.ProductInput{
		Name:        strings.TrimSpace(in.name),
		Description: strings.TrimSpace(in.description),
		Category:    strings.TrimSpace(in.category),
		PriceCents:  price,
		VATRateBP:   vat,
	}
}

// Champs communs à la création et à la modification
func (m *Model) productFields() []huh.Field {
	in := &m.productInputs
	return []huh.Field{
		huh.NewInput().Title("Nom").Value(&in.name).Validate(huh.ValidateNotEmpty()),
		huh.NewText().Title("Description").Value(&in.description),
		huh.NewInput().Title("Catégorie").Value(&in.category).Validate(huh.ValidateNotEmpty()),
		huh.NewInput().Title("Prix HT (€)").Value(&in.price).Validate(func(s string) error {
			_, err := money.ParseEuros(s)
			return err
		}),
		huh.NewInput().Title("TVA (%)").Value(&in.vat).Validate(func(s string) error {
			_, err := money.ParseVAT(s)
			return err
		}),
	}
}

// Résultat d'une action sur un produit (créer, modifier, supprimer)
type productActionMsg struct {
	info string
	err  error
}

// TVA pré-remplie à 20 %, le taux normal en France
func (m *Model) openCreateProduct() tea.Cmd {
	m.productInputs = productInputs{vat: "20"}
	return m.openForm("Nouveau produit", screenProducts, m.createProductCmd, m.productFields()...)
}

func (m *Model) createProductCmd() tea.Cmd {
	api, in := m.api, m.productInputs.toAPI()
	return func() tea.Msg {
		product, err := api.CreateProduct(context.Background(), in)
		return productActionMsg{info: "Produit " + product.Reference + " créé.", err: err}
	}
}

// Formulaire pré-rempli avec les valeurs actuelles ; la référence ne change pas
func (m *Model) openEditProduct(p apiclient.Product) tea.Cmd {
	m.productInputs = productInputs{
		name:        p.Name,
		description: p.Description,
		category:    p.Category,
		price:       money.FormatEuros(p.PriceCents),
		vat:         money.FormatVAT(p.VATRateBP),
	}
	submit := func() tea.Cmd { return m.updateProductCmd(p.Reference) }
	return m.openForm("Modifier "+p.Reference, screenProducts, submit, m.productFields()...)
}

func (m *Model) updateProductCmd(reference string) tea.Cmd {
	api, in := m.api, m.productInputs.toAPI()
	return func() tea.Msg {
		_, err := api.UpdateProduct(context.Background(), reference, in)
		return productActionMsg{info: "Produit " + reference + " modifié.", err: err}
	}
}

// Même confirmation que pour un utilisateur. Le serveur refuse (409) si le produit
// est dans un panier ou une commande : l'erreur s'affiche alors sur la liste.
func (m *Model) openDeleteProduct(p apiclient.Product) tea.Cmd {
	m.confirmDelete = false
	submit := func() tea.Cmd { return m.deleteProductCmd(p.Reference) }
	return m.openForm("Supprimer un produit", screenProducts, submit,
		huh.NewConfirm().
			Title("Supprimer "+p.Reference+" ("+p.Name+") ?").
			Description("Cette action est définitive.").
			Affirmative("Supprimer").
			Negative("Annuler").
			Value(&m.confirmDelete),
	)
}

func (m *Model) deleteProductCmd(reference string) tea.Cmd {
	api, confirmed := m.api, m.confirmDelete
	return func() tea.Msg {
		if !confirmed {
			return productActionMsg{info: "Suppression annulée."}
		}
		err := api.DeleteProduct(context.Background(), reference)
		return productActionMsg{info: "Produit " + reference + " supprimé.", err: err}
	}
}

// Succès : on recharge la liste. Erreur : on l'affiche sur la liste, sans recharger.
func (m *Model) handleProductAction(msg productActionMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.loading = false
		m.err = msg.err
		m.screen = screenProducts
		return m, nil
	}
	cmd := m.openProducts()
	m.info = msg.info
	return m, cmd
}

func (m *Model) updateProducts(msg tea.Msg) (tea.Model, tea.Cmd) {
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
	if isKey && key.String() == "n" {
		m.info = ""
		return m, m.openCreateProduct()
	}
	if isKey && len(m.products) > 0 {
		product := m.products[m.productTable.Cursor()]
		switch key.String() {
		case "e":
			m.info = ""
			return m, m.openEditProduct(product)
		case "d", "delete":
			m.info = ""
			return m, m.openDeleteProduct(product)
		}
	}

	var cmd tea.Cmd
	m.productTable, cmd = m.productTable.Update(msg)
	return m, cmd
}

func (m *Model) viewProducts() string {
	s := titleStyle.Render("Produits") + "\n"
	if m.loading {
		return s + m.spinner.View() + " Chargement…"
	}
	s += m.productTable.View() + "\n"
	s += fmt.Sprintf("%d produit(s)\n", len(m.products))
	s += m.renderMessages()
	return s + helpStyle.Render("↑/↓ naviguer • n nouveau • e modifier • d supprimer • échap menu")
}
