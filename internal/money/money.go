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

// Lit un nombre positif ("19,99" ou "19.99") et le multiplie par factor, arrondi.
// Une saisie vide vaut 0. ok = false si la saisie n'est pas un nombre positif.
func parseScaled(s string, factor float64) (int64, bool) {
	// Accepte aussi les valeurs produites par FormatEuros / FormatVAT ("19,99 €", "5.5 %")
	s = strings.ReplaceAll(s, "€", "")
	s = strings.ReplaceAll(s, "%", "")
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	if s == "" {
		return 0, true
	}
	value, err := strconv.ParseFloat(s, 64)
	if err != nil || value < 0 {
		return 0, false
	}
	return int64(math.Round(value * factor)), true
}

// "19,99" ou "19.99" -> 1999 centimes. Une saisie vide vaut 0.
func ParseEuros(s string) (int64, error) {
	cents, ok := parseScaled(s, centsPerEuro)
	if !ok {
		return 0, errors.New("montant invalide (exemple : 19,99)")
	}
	return cents, nil
}

// TVA en % -> points de base : "20" -> 2000, "5,5" -> 550. Une saisie vide vaut 0.
func ParseVAT(s string) (int, error) {
	basisPoints, ok := parseScaled(s, basisPointsPerPercent)
	if !ok {
		return 0, errors.New("taux de TVA invalide (exemple : 20 ou 5,5)")
	}
	return int(basisPoints), nil
}

// 1999 -> "19,99 €"
func FormatEuros(cents int64) string {
	return fmt.Sprintf("%d,%02d €", cents/centsPerEuro, cents%centsPerEuro)
}

// TVA en points de base : 2000 -> "20 %", 550 -> "5.5 %"
func FormatVAT(basisPoints int) string {
	return fmt.Sprintf("%g %%", float64(basisPoints)/basisPointsPerPercent)
}
