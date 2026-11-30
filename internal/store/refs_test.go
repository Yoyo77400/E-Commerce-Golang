package store

import (
	"regexp"
	"testing"
)

func TestGenerateUniqueReferenceID(t *testing.T) {
	for _, prefix := range []string{PrefixProduct, PrefixCart, PrefixOrder} {
		ref := GenerateUniqueReferenceID(prefix)
		if !regexp.MustCompile(`^` + prefix + `-[A-Z2-7]{6}$`).MatchString(ref) {
			t.Errorf("GenerateUniqueReferenceID(%q) = %q ; format inattendu", prefix, ref)
		}
	}
}

func TestGenerateCodeForConfirmOrReset(t *testing.T) {
	if code := GenerateCodeForConfirmOrReset(); len(code) != 8 {
		t.Errorf("code %q de longueur %d ; attendu 8", code, len(code))
	}
}

func TestGenerateNewSessionToken(t *testing.T) {
	first, second := GenerateNewSessionToken(), GenerateNewSessionToken()
	if first == "" || first == second {
		t.Errorf("jetons %q et %q ; attendu deux jetons non vides et différents", first, second)
	}
}
