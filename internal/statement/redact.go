package statement

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Kind é o tipo de dado mascarado.
type Kind string

// Tipos de dado mascarado e a marca que fica no lugar (ADR 0017 §3b).
const (
	KindOwner   Kind = "[você]"
	KindPerson  Kind = "[pessoa]"
	KindCPF     Kind = "[cpf]"
	KindCNPJ    Kind = "[cnpj]"
	KindCard    Kind = "[cartão]"
	KindAccount Kind = "[conta]"
	KindEmail   Kind = "[email]"
	KindPhone   Kind = "[tel]"
	KindKey     Kind = "[chave]"
	KindNumber  Kind = "[n]"
)

// Counts conta quantas vezes cada tipo foi mascarado.
type Counts map[Kind]int

// Add soma outra contagem nesta.
func (c Counts) Add(o Counts) {
	for k, n := range o {
		c[k] += n
	}
}

// Total é quantos dados foram mascarados ao todo.
func (c Counts) Total() int {
	t := 0
	for _, n := range c {
		t += n
	}
	return t
}

var describeOrder = []struct {
	k     Kind
	label string
}{
	{KindOwner, "seu nome"}, {KindCPF, "CPF"}, {KindCNPJ, "CNPJ"}, {KindPerson, "nomes em Pix/TED"},
	{KindCard, "cartão"}, {KindAccount, "agência/conta"}, {KindEmail, "e-mail"}, {KindPhone, "telefone"},
	{KindKey, "chave Pix"}, {KindNumber, "outros números"},
}

// Describe resume a contagem para o usuário: "seu nome (3×), CPF (1×), nomes em Pix/TED (12×)".
// Vazio se nada foi mascarado.
func (c Counts) Describe() string {
	var parts []string
	for _, d := range describeOrder {
		if n := c[d.k]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s (%d×)", d.label, n))
		}
	}
	return strings.Join(parts, ", ")
}

// pattern é uma máscara por expressão regular. As expressões são feitas para não pegar datas
// (com "/") nem valores (com vírgula e centavos).
type pattern struct {
	kind Kind
	re   *regexp.Regexp
}

// Na ordem: os padrões mais específicos antes dos genéricos.
var patterns = []pattern{
	{KindEmail, regexp.MustCompile(`[\w.+-]+@[\w-]+(\.[\w-]+)+`)},
	{KindKey, regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)},
	{KindCNPJ, regexp.MustCompile(`\b\d{2}\.\d{3}\.\d{3}/\d{4}-\d{2}\b`)},
	{KindCPF, regexp.MustCompile(`[\d*]{3}\.[\d*]{3}\.[\d*]{3}-[\d*]{2}`)},
	{KindCard, regexp.MustCompile(`(?i)(\*{2,}|x{4,}|•{2,})[\s.-]?\d{4}\b|\bfinal\s*:?\s*\d{4}\b|\b\d{4}([ -]\d{4}){2,3}\b|\b\d{4}[ .]?[*x•]{4,}[ .]?[*x•]{0,4}[ .]?\d{4}\b`)},
	{KindPhone, regexp.MustCompile(`(\+55\s?)?\(\d{2}\)\s?9?\d{4}-?\d{4}\b|\b\d{2}\s9\d{4}-\d{4}\b|\b0[3589]00[\s-]?\d{3}[\s-]?\d{4}\b`)},
	{KindAccount, regexp.MustCompile(`(?i)\b(ag(ência|encia)?\.?|ag[eê]ncia)\s*:?\s*\d{3,5}(-[\dx])?\b|\b(c/?c|conta(\s+corrente|\s+poupan[çc]a)?)\s*:?\s*(n[ºo°]\.?\s*)?\d{3,13}(-[\dx])?\b`)},
}

// reDigits pega sequências longas de dígitos que sobraram (CPF ou CNPJ sem pontuação, cartão,
// documento, código de autenticação).
var reDigits = regexp.MustCompile(`\d{6,}`)

// Redactor mascara os dados pessoais de uma linha (ADR 0017 §3b).
type Redactor struct {
	owners []*regexp.Regexp
}

// NewRedactor prepara as máscaras. ownerNames são os seus nomes como aparecem nos extratos; a
// comparação ignora maiúsculas, acentos e espaços repetidos.
func NewRedactor(ownerNames []string) *Redactor {
	r := &Redactor{}
	// os nomes mais longos primeiro, para "João Lucas Vieira" ganhar de "João Lucas"
	names := append([]string(nil), ownerNames...)
	sort.SliceStable(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	for _, n := range names {
		words := strings.Fields(n)
		if len(words) == 0 {
			continue
		}
		parts := make([]string, len(words))
		for i, w := range words {
			parts[i] = accentInsensitive(w)
		}
		// \b do Go é só ASCII: a fronteira é "não letra" (ou começo/fim)
		r.owners = append(r.owners, regexp.MustCompile(`(?i)(^|[^\p{L}])(`+strings.Join(parts, `\s+`)+`)([^\p{L}]|$)`))
	}
	return r
}

// Redact devolve a linha mascarada e quantos dados de cada tipo saíram.
func (r *Redactor) Redact(line string) (string, Counts) {
	c := Counts{}
	s := line
	for _, p := range patterns {
		s = replaceGuarded(p.re, s, func(string) Kind { return p.kind }, c)
	}
	for _, re := range r.owners {
		s = replaceBounded(re, s, KindOwner, c)
	}
	s = maskPeople(s, c)
	s = replaceGuarded(reDigits, s, func(d string) Kind {
		switch len(d) {
		case 11:
			return KindCPF
		case 14:
			return KindCNPJ
		case 15, 16, 19:
			return KindCard
		}
		return KindNumber
	}, c)
	return s, c
}

// replaceGuarded troca cada ocorrência de re pela marca de kindOf, menos as que são a parte
// inteira de um valor ("123" em "Conta 123,45", "1234567" em "1234567,89").
func replaceGuarded(re *regexp.Regexp, s string, kindOf func(string) Kind, c Counts) string {
	var b strings.Builder
	last := 0
	for _, m := range re.FindAllStringIndex(s, -1) {
		if m[1]+1 < len(s) && (s[m[1]] == ',' || s[m[1]] == '.') && s[m[1]+1] >= '0' && s[m[1]+1] <= '9' {
			continue
		}
		k := kindOf(s[m[0]:m[1]])
		b.WriteString(s[last:m[0]])
		b.WriteString(string(k))
		c[k]++
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// replaceBounded troca o grupo 2 de re (o nome entre fronteiras) por kind, mantendo as fronteiras.
func replaceBounded(re *regexp.Regexp, s string, kind Kind, c Counts) string {
	for {
		m := re.FindStringSubmatchIndex(s)
		if m == nil {
			return s
		}
		s = s[:m[4]] + string(kind) + s[m[5]:]
		c[kind]++
	}
}

var accentClass = map[rune]string{
	'a': "aáàâãä", 'e': "eéèêë", 'i': "iíìîï", 'o': "oóòôõö", 'u': "uúùûü", 'c': "cç", 'n': "nñ",
}

// accentInsensitive transforma "João" em "j[oóòôõö][aáàâãä][oóòôõö]" (com (?i) pega maiúsculas).
func accentInsensitive(word string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(word) {
		base := fold(r)
		if cls, ok := accentClass[base]; ok {
			b.WriteString("[" + cls + "]")
			continue
		}
		b.WriteString(regexp.QuoteMeta(string(r)))
	}
	return b.String()
}

// fold tira o acento de uma letra minúscula.
func fold(r rune) rune {
	for base, cls := range accentClass {
		if strings.ContainsRune(cls, r) {
			return base
		}
	}
	return r
}

// foldUpper normaliza uma palavra para comparar com as listas: maiúsculas, sem acento, sem
// pontuação nas pontas.
func foldUpper(w string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(w) {
		b.WriteRune(unicode.ToUpper(fold(r)))
	}
	return strings.Trim(b.String(), ".,;:-")
}

// rePayment acha o começo de um Pix/TED/DOC/transferência.
var rePayment = regexp.MustCompile(`(?i)(^|[^\p{L}])(pix|ted|doc|transfer[eê]ncia|transf\.?)([^\p{L}]|$)`)

// Palavras entre "PIX" e o nome: "PIX ENVIADO PARA", "TED RECEBIDA DE", "Pix - Enviado:".
var connectors = map[string]bool{
	"ENVIADO": true, "ENVIADA": true, "RECEBIDO": true, "RECEBIDA": true, "PARA": true, "DE": true,
	"DO": true, "DA": true, "P/": true, "REALIZADO": true, "REALIZADA": true, "EM": true, "-": true,
	"": true, "TRANSF": true, "TRANSFERENCIA": true, "ENTRADA": true, "SAIDA": true, "QR": true,
	"CODE": true, "AGENDADO": true, "AGENDADA": true, "DEVOLVIDO": true, "DEVOLVIDA": true,
	"DEVOLUCAO": true, "ESTORNO": true, "CREDITO": true, "DEBITO": true, "MESMA": true,
	"TITULARIDADE": true, "OUTRA": true, "OUTRO": true, "CHAVE": true, "VIA": true, "APP": true,
	"PROGRAMADO": true, "PROGRAMADA": true, "INSTANTANEO": true, "AUTOMATICO": true, "PELO": true,
	"PELA": true, "PIX": true, "TED": true, "DOC": true,
}

// Palavras que indicam empresa: um Pix para "PADARIA SAO JOSE LTDA" fica como está, porque o nome
// da loja é o que permite categorizar.
var companyWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`LTDA ME MEI EPP EIRELI SA S/A S.A CIA COMERCIO COM SERVICOS SERVICO
		LOJA LOJAS MERCADO SUPERMERCADO SUPERMERCADOS MINIMERCADO MERCEARIA ATACADO ATACADAO HORTIFRUTI
		FARMACIA FARMACIAS DROGARIA DROGARIAS PADARIA PANIFICADORA RESTAURANTE LANCHONETE LANCHES BAR
		POSTO COMBUSTIVEIS AUTO PECAS PAGAMENTOS PAGAMENTO PAG IFOOD UBER NETFLIX SPOTIFY AMAZON
		MERCADOPAGO PAGSEGURO PICPAY BANCO INSTITUICAO CONDOMINIO ESCOLA COLEGIO FACULDADE CURSO
		CLINICA HOSPITAL LABORATORIO ACADEMIA TELECOM INTERNET ENERGIA SANEAMENTO AGUA GAS SEGUROS
		SEGURADORA IMOBILIARIA IGREJA ASSOCIACAO TECNOLOGIA DISTRIBUIDORA INDUSTRIA EMPREENDIMENTOS
		PARTICIPACOES HOLDING ELETRONICOS MOVEIS MATERIAIS CONSTRUCAO PET PETSHOP HOTEL POUSADA PIZZARIA
		HAMBURGUERIA SORVETERIA CAFE CAFETERIA OTICA BOUTIQUE MODA CALCADOS PAPELARIA LIVRARIA SHOPPING
		ESTACIONAMENTO OFICINA LAVANDERIA BARBEARIA SALAO ESTETICA ODONTOLOGIA CONSULTORIO ADVOCACIA
		CONTABILIDADE GOVERNO PREFEITURA RECEITA DETRAN TRIBUTOS IMPOSTO`) {
		companyWords[w] = true
	}
}

// maskPeople troca o nome de quem mandou ou recebeu um Pix/TED/DOC por [pessoa], a menos que
// pareça uma empresa ou já tenha sido mascarado ([você]).
func maskPeople(s string, c Counts) string {
	var out strings.Builder
	rest := s
	for {
		m := rePayment.FindStringSubmatchIndex(rest)
		if m == nil {
			out.WriteString(rest)
			return out.String()
		}
		after := m[5] // logo depois da palavra (Pix, TED…)
		out.WriteString(rest[:after])
		rest = rest[after:]

		// pula os conectores
		pos := 0
		for {
			w, start, end := nextToken(rest, pos)
			if start < 0 || !connectors[foldUpper(w)] {
				break
			}
			pos = end
		}
		// junta até 6 palavras só de letras
		nameStart, nameEnd, words, isCompany := -1, -1, 0, false
		p := pos
		for words < 6 {
			w, start, end := nextToken(rest, p)
			if w == "" || !isNameWord(w) {
				break
			}
			if nameStart < 0 {
				nameStart = start
			}
			nameEnd, p, words = end, end, words+1
			if companyWords[foldUpper(w)] {
				isCompany = true
			}
		}
		if words == 0 || isCompany || strings.Contains(s, string(KindCNPJ)) {
			continue
		}
		name := strings.TrimRight(rest[nameStart:nameEnd], ".,;:")
		nameEnd = nameStart + len(name)
		out.WriteString(rest[:nameStart] + string(KindPerson))
		rest = rest[nameEnd:]
		c[KindPerson]++
	}
}

// nextToken devolve a próxima palavra (separada por espaço) a partir de pos, com as posições.
func nextToken(s string, pos int) (string, int, int) {
	i := pos
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == ':') {
		i++
	}
	if i >= len(s) {
		return "", -1, -1
	}
	j := i
	for j < len(s) && s[j] != ' ' && s[j] != '\t' {
		j++
	}
	return s[i:j], i, j
}

// isNameWord: só letras (aceita ' . e - no meio, como em D'ÁVILA, J. e ANNE-MARIE).
func isNameWord(w string) bool {
	letters := 0
	for _, r := range strings.TrimRight(w, ".,;:") {
		switch {
		case unicode.IsLetter(r):
			letters++
		case r == '\'' || r == '.' || r == '-':
		default:
			return false
		}
	}
	return letters > 0
}
