package admin

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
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
	m.table.SetRows(rows)
	return m, nil
}
