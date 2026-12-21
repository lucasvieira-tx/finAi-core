package ai

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// MicroPerUSD: valores em dólar são int64 em micro-dólares (1 USD = 1.000.000).
const MicroPerUSD int64 = 1_000_000

// ParseUSD lê um valor em dólares ("5", "0.15", "0,15", "2.5") e devolve micro-dólares.
// Aceita até 6 casas decimais; ponto ou vírgula como separador decimal (sem milhar).
func ParseUSD(s string) (int64, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "$"))
	s = strings.Replace(s, ",", ".", 1)
	if s == "" || strings.HasPrefix(s, "-") {
		return 0, errors.New("valor em dólar inválido")
	}
	intPart, frac, _ := strings.Cut(s, ".")
	if intPart == "" {
		intPart = "0"
	}
	if len(frac) > 6 || len(intPart) > 9 || !isDigits(intPart) || !isDigits(frac) {
		return 0, fmt.Errorf("valor em dólar inválido: %q", s)
	}
	whole, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, err
	}
	frac += strings.Repeat("0", 6-len(frac))
	f, _ := strconv.ParseInt(frac, 10, 64)
	return whole*MicroPerUSD + f, nil
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// FormatUSD: 40000 → "US$ 0,04"; 5000000 → "US$ 5,00"; valores entre 0 e 1 centavo → "< US$ 0,01".
func FormatUSD(micro int64) string {
	if micro > 0 && micro < 10_000 {
		return "< US$ 0,01"
	}
	cents := (micro + 5_000) / 10_000 // arredonda para o centavo
	return fmt.Sprintf("US$ %d,%02d", cents/100, cents%100)
}

// Cost calcula o custo de uma chamada, arredondando para cima (nunca subestima o gasto).
// Preços em micro-dólares por 1 milhão de tokens.
func Cost(inputTokens, outputTokens, priceInPer1M, priceOutPer1M int64) int64 {
	total := inputTokens*priceInPer1M + outputTokens*priceOutPer1M
	return (total + 999_999) / 1_000_000
}
