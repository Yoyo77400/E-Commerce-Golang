// Package money convertit les montants entre la saisie / l'affichage (euros, %)
// et le format de l'API (centimes, points de base). Partagé par les TUI client et admin.
package money

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	centsPerEuro          = 100
	basisPointsPerPercent = 100
)

// "19,99" ou "19.99" -> 1999 centimes. Une saisie vide vaut 0.
func ParseEuros(s string) (int64, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	if s == "" {
		return 0, nil
	}
	value, err := strconv.ParseFloat(s, 64)
	if err != nil || value < 0 {
		return 0, errors.New("montant invalide (exemple : 19,99)")
	}
	return int64(math.Round(value * centsPerEuro)), nil
}

// 1999 -> "19,99 €"
func FormatEuros(cents int64) string {
	return fmt.Sprintf("%d,%02d €", cents/centsPerEuro, cents%centsPerEuro)
}

// TVA en points de base : 2000 -> "20 %", 550 -> "5.5 %"
func FormatVAT(basisPoints int) string {
	return fmt.Sprintf("%g %%", float64(basisPoints)/basisPointsPerPercent)
}
