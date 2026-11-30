package admin

import (
	"context"
	"errors"
	"fmt"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/yoyo77400/E-Commerce-Golang/internal/apiclient"
)

const usersTableHeight = 10

func newUserTable() table.Model {
	columns := []table.Column{
		{Title: "ID", Width: 5},
		{Title: "Email", Width: 30},
		{Title: "Rôle", Width: 10},
		{Title: "Confirmé", Width: 9},
		{Title: "Créé le", Width: 11},
	}
	styles := table.DefaultStyles()
	styles.Selected = styles.Selected.Foreground(lipgloss.Color("#FFA500")).Bold(true)

	return table.New(
		table.WithColumns(columns),
		table.WithHeight(usersTableHeight),
		table.WithWidth(tableWidth(columns, styles)),
		table.WithFocused(true),
		table.WithStyles(styles),
	)
}

type usersResultMsg struct {
	users []apiclient.User
	err   error
}

func (m *Model) openUsers() tea.Cmd {
	m.screen = screenUsers
	m.info = ""
	api := m.api
	return m.startLoading(func() tea.Msg {
		users, err := api.ListUsers(context.Background())
		return usersResultMsg{users: users, err: err}
	})
}

func (m *Model) handleUsers(msg usersResultMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	m.err = msg.err
	m.users = msg.users

	rows := []table.Row{}
	for _, u := range m.users {
		confirmed := "non"
		if u.ConfirmedAt != nil {
			confirmed = "oui"
		}
		rows = append(rows, table.Row{
			fmt.Sprint(u.ID), u.Email, u.Role, confirmed, u.CreatedAt.Format("02/01/2006"),
		})
	}
	m.userTable.SetRows(rows)
	return m, nil
}

// Résultat d'une action sur un utilisateur (confirmer, changer de rôle, supprimer)
type userActionMsg struct {
	info string
	err  error
}

func (m *Model) confirmUserCmd(user apiclient.User) tea.Cmd {
	api := m.api
	return func() tea.Msg {
		_, err := api.ConfirmUser(context.Background(), user.ID)
		return userActionMsg{info: user.Email + " est confirmé.", err: err}
	}
}

// Bascule le rôle : client -> admin, admin -> client
func (m *Model) toggleRoleCmd(user apiclient.User) tea.Cmd {
	role := roleAdmin
	if user.Role == roleAdmin {
		role = roleCustomer
	}
	api := m.api
	return func() tea.Msg {
		_, err := api.SetUserRole(context.Background(), user.ID, role)
		return userActionMsg{info: user.Email + " a maintenant le rôle " + role + ".", err: err}
	}
}

// Même règle que le serveur (api/users.go)
const minPasswordLength = 8

func (m *Model) openCreateUser() tea.Cmd {
	m.email, m.password, m.role, m.confirmed = "", "", roleCustomer, true
	return m.openForm("Nouvel utilisateur", screenUsers, m.createUserCmd,
		huh.NewInput().Title("Email").Value(&m.email).Validate(huh.ValidateNotEmpty()),
		huh.NewInput().Title("Mot de passe").EchoMode(huh.EchoModePassword).Value(&m.password).
			Validate(func(s string) error {
				if len(s) < minPasswordLength {
					return errors.New("8 caractères minimum")
				}
				return nil
			}),
		huh.NewSelect[string]().Title("Rôle").Value(&m.role).
			Options(huh.NewOption("Client", roleCustomer), huh.NewOption("Admin", roleAdmin)),
		huh.NewConfirm().Title("Compte déjà confirmé ?").Value(&m.confirmed),
	)
}

func (m *Model) createUserCmd() tea.Cmd {
	api, email, password, role, confirmed := m.api, m.email, m.password, m.role, m.confirmed
	return func() tea.Msg {
		_, err := api.CreateUser(context.Background(), email, password, role, confirmed)
		return userActionMsg{info: email + " a été créé.", err: err}
	}
}

// La suppression passe par un formulaire de confirmation (oui / non)
func (m *Model) openDeleteUser(user apiclient.User) tea.Cmd {
	m.confirmDelete = false
	submit := func() tea.Cmd { return m.deleteUserCmd(user) }
	return m.openForm("Supprimer un utilisateur", screenUsers, submit,
		huh.NewConfirm().
			Title("Supprimer "+user.Email+" ?").
			Description("Cette action est définitive.").
			Affirmative("Supprimer").
			Negative("Annuler").
			Value(&m.confirmDelete),
	)
}

func (m *Model) deleteUserCmd(user apiclient.User) tea.Cmd {
	api, confirmed := m.api, m.confirmDelete
	return func() tea.Msg {
		if !confirmed {
			return userActionMsg{info: "Suppression annulée."}
		}
		err := api.DeleteUser(context.Background(), user.ID)
		return userActionMsg{info: user.Email + " a été supprimé.", err: err}
	}
}

// Succès : on recharge la liste pour voir le changement. Erreur : on l'affiche sans recharger.
func (m *Model) handleUserAction(msg userActionMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.loading = false
		m.err = msg.err
		m.screen = screenUsers // au cas où l'action venait du formulaire de suppression
		return m, nil
	}
	cmd := m.openUsers()
	m.info = msg.info
	return m, cmd
}

func (m *Model) updateUsers(msg tea.Msg) (tea.Model, tea.Cmd) {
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
		return m, m.openCreateUser()
	}
	if isKey && len(m.users) > 0 {
		user := m.users[m.userTable.Cursor()]
		switch key.String() {
		case "c":
			m.info = ""
			return m, m.startLoading(m.confirmUserCmd(user))
		case "r":
			m.info = ""
			return m, m.startLoading(m.toggleRoleCmd(user))
		case "d", "delete":
			m.info = ""
			return m, m.openDeleteUser(user)
		}
	}

	var cmd tea.Cmd
	m.userTable, cmd = m.userTable.Update(msg)
	return m, cmd
}

func (m *Model) viewUsers() string {
	s := titleStyle.Render("Utilisateurs") + "\n"
	if m.loading {
		return s + m.spinner.View() + " Chargement…"
	}
	s += m.userTable.View() + "\n"
	s += fmt.Sprintf("%d utilisateur(s)\n", len(m.users))
	s += m.renderMessages()
	return s + helpStyle.Render("↑/↓ naviguer • n nouveau • c confirmer • r changer de rôle • d supprimer • échap menu")
}
