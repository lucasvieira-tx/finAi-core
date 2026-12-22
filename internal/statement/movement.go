package statement

import "regexp"

var (
	// 45,90 · 1.234,56 · -R$ 10,00 (o sinal e o R$ não importam aqui)
	reMoney = regexp.MustCompile(`(^|[^\d.,])\d{1,3}(\.\d{3})*,\d{2}([^\d]|$)`)
	// 05/11 · 05/11/2026 · 05/11/26
	reDateNum = regexp.MustCompile(`(^|[^\d/])\d{1,2}/\d{1,2}(/(\d{4}|\d{2}))?([^\d/]|$)`)
	// 05 NOV · 5 de novembro · 05/NOV · 05 NOV 2026
	reDateMonth = regexp.MustCompile(`(?i)(^|[^\d])\d{1,2}\s*(de\s+|/|-)?\s*(jan(eiro)?|fev(ereiro)?|mar(ço|co)?|abr(il)?|mai(o)?|jun(ho)?|jul(ho)?|ago(sto)?|set(embro)?|out(ubro)?|nov(embro)?|dez(embro)?)\.?([^\p{L}]|$)`)
)

// IsMovement diz se a linha tem cara de lançamento: uma data ou um valor em reais. As outras
// (nome, CPF, endereço, agência, SAC, texto legal) não saem do bot (ADR 0017 §3a).
func IsMovement(line string) bool {
	return reMoney.MatchString(line) || reDateNum.MatchString(line) || reDateMonth.MatchString(line)
}
