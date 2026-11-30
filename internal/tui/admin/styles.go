package admin

import (
	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
)

// Palette orange/ambre : distingue l'interface admin du client (violet)
var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1A1A1A")).Background(lipgloss.Color("#FFA500")).Padding(0, 1).MarginBottom(1)
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFA500"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5F87"))
	infoStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#04B575"))
	helpStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#626262")).MarginTop(1)
	appStyle      = lipgloss.NewStyle().Padding(1, 2)
)

// Largeur totale du tableau : colonnes + padding de chaque cellule.
// Sans largeur, le viewport du tableau vaut 0 et aucune ligne ne s'affiche.
func tableWidth(columns []table.Column, styles table.Styles) int {
	width := 0
	for _, column := range columns {
		width += column.Width + styles.Cell.GetHorizontalFrameSize()
	}
	return width
}
