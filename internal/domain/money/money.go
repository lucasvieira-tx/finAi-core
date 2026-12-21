// Package money converte valores em reais (texto) para centavos (int64) e de volta.
// Regra do projeto: dinheiro é sempre int64 em centavos, nunca float.
package money

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// MaxCents é o maior valor aceito (R$ 100 milhões): evita estouro e erro de digitação absurdo.
const MaxCents int64 = 100_000_000_00

// Erros de Parse.
var (
	ErrEmpty    = errors.New("valor vazio")
	ErrInvalid  = errors.New("valor inválido")
	ErrNotPos   = errors.New("o valor precisa ser maior que zero")
	ErrTooLarge = errors.New("valor grande demais")
)

// Parse lê um valor positivo em reais e devolve centavos. Aceita:
//
//	45 · 45,9 · 45,90 · 1.234,56 · 1234,56 · R$ 10 · r$10,00
//	45.90 e 45.9 (ponto como decimal quando há 1 ou 2 casas)
//	1.234 e 1.234.567 (ponto como milhar quando os grupos têm 3 dígitos)
func Parse(s string) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "R$"), "r$")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, ErrEmpty
	}
	if strings.HasPrefix(s, "-") {
		return 0, ErrNotPos
	}

	intPart, frac, err := split(s)
	if err != nil {
		return 0, err
	}
	if intPart == "" {
		intPart = "0"
	}
	if !digits(intPart) || !digits(frac) || len(frac) > 2 {
		return 0, ErrInvalid
	}
	if len(intPart) > 12 {
		return 0, ErrTooLarge
	}

	reais, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, ErrInvalid
	}
	for len(frac) < 2 {
		frac += "0"
	}
	cents, _ := strconv.ParseInt(frac, 10, 64)

	total := reais*100 + cents
	switch {
	case total <= 0:
		return 0, ErrNotPos
	case total > MaxCents:
		return 0, ErrTooLarge
	}
	return total, nil
}

// split separa parte inteira (sem separadores de milhar) e parte decimal.
func split(s string) (intPart, frac string, err error) {
	if strings.Count(s, ",") > 1 {
		return "", "", ErrInvalid
	}
	if i := strings.IndexByte(s, ','); i >= 0 {
		// vírgula = decimal; pontos à esquerda = milhar
		intPart, frac = s[:i], s[i+1:]
		if frac == "" {
			return "", "", ErrInvalid
		}
		if strings.Contains(frac, ".") {
			return "", "", ErrInvalid
		}
		intPart, err = stripThousands(intPart)
		return intPart, frac, err
	}

	if !strings.Contains(s, ".") {
		return s, "", nil
	}
	last := strings.LastIndexByte(s, '.')
	tail := s[last+1:]
	if strings.Count(s, ".") == 1 && len(tail) >= 1 && len(tail) <= 2 {
		return s[:last], tail, nil // 45.9 / 45.90
	}
	intPart, err = stripThousands(s)
	return intPart, "", err
}

// stripThousands valida e remove pontos de milhar: "1.234.567" → "1234567".
func stripThousands(s string) (string, error) {
	if !strings.Contains(s, ".") {
		return s, nil
	}
	groups := strings.Split(s, ".")
	if len(groups[0]) == 0 || len(groups[0]) > 3 {
		return "", ErrInvalid
	}
	for _, g := range groups[1:] {
		if len(g) != 3 {
			return "", ErrInvalid
		}
	}
	return strings.Join(groups, ""), nil
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Format formata centavos no padrão brasileiro: 123456 → "R$ 1.234,56"; -500 → "-R$ 5,00".
func Format(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	reais := strconv.FormatInt(cents/100, 10)
	var b strings.Builder
	for i, r := range reais {
		if i > 0 && (len(reais)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return fmt.Sprintf("%sR$ %s,%02d", sign, b.String(), cents%100)
}
