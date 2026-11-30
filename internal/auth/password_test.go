package auth

import (
	"strings"
	"testing"
)

func TestHashAndCheckPassword(t *testing.T) {
	stored, err := HashPassword("motdepasse")
	if err != nil {
		t.Fatalf("HashPassword erreur = %v", err)
	}

	salt, hash, ok := strings.Cut(stored, "$")
	if !ok || len(salt) != saltLength*2 || len(hash) != hashLength*2 {
		t.Errorf("format inattendu %q ; attendu sel$hash en hexa", stored)
	}
	if !CheckPassword("motdepasse", stored) {
		t.Error("CheckPassword refuse le bon mot de passe")
	}
	if CheckPassword("mauvais", stored) {
		t.Error("CheckPassword accepte un mauvais mot de passe")
	}

	other, err := HashPassword("motdepasse")
	if err != nil {
		t.Fatalf("HashPassword erreur = %v", err)
	}
	if other == stored {
		t.Error("deux hachages du même mot de passe sont identiques : le sel n'est pas aléatoire")
	}
}

func TestCheckPasswordMalformed(t *testing.T) {
	for _, stored := range []string{"", "sansseparateur", "zz$zz"} {
		if CheckPassword("motdepasse", stored) {
			t.Errorf("CheckPassword(%q) = true ; attendu false", stored)
		}
	}
}
