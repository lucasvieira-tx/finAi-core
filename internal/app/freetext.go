package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
)

// MaxFreeTextLen limita o texto livre enviado à IA (em caracteres), ADR 0008 §5.
const MaxFreeTextLen = 500

// MaxPastDays é o quanto no passado uma data extraída pode estar.
const MaxPastDays = 60

// Erros do texto livre. Os erros de ai (ErrDisabled, ErrBudgetExceeded…) também passam por aqui.
var (
	ErrTextTooLong     = fmt.Errorf("texto com mais de %d caracteres", MaxFreeTextLen)
	ErrNotATransaction = errors.New("o texto não é um lançamento")
	ErrMissingAmount   = errors.New("o texto não tem um valor válido")
)

// StructuredAI é a parte do cliente de IA usada aqui (implementada por *ai.Client).
type StructuredAI interface {
	Structured(ctx context.Context, req ai.Request, out any) error
}

// FreeText transforma texto livre em lançamento pendente, com a IA extraindo os campos e o
// código validando cada um (ADR 0008 §1).
type FreeText struct {
	ledger *Ledger
	ai     StructuredAI
	tr     Transcriber // áudio (opcional)
	loc    *time.Location
	now    func() time.Time
}

// NewFreeText cria o FreeText. now pode ser nil (time.Now).
func NewFreeText(l *Ledger, client StructuredAI, loc *time.Location, now func() time.Time) *FreeText {
	if now == nil {
		now = time.Now
	}
	return &FreeText{ledger: l, ai: client, loc: loc, now: now}
}

// extraction é a resposta da IA. Todos os campos são texto ou enum: nada de número em float.
type extraction struct {
	Intent         string          `json:"intent"` // transaction | question | other (vazio = transaction)
	Query          queryExtraction `json:"query"`  // só com intent = question
	IsTransaction  bool            `json:"is_transaction"`
	Kind           string          `json:"kind"`
	Amount         string          `json:"amount"`
	Date           string          `json:"date"`
	Description    string          `json:"description"`
	CategoryTag    string          `json:"category_tag"`
	Account        string          `json:"account"`
	Installments   int             `json:"installments"`
	PerInstallment bool            `json:"amount_per_installment"`
}

var extractionSchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"intent", "query", "is_transaction", "kind", "amount", "date", "description", "category_tag", "account", "installments", "amount_per_installment"},
	"properties": map[string]any{
		"intent":                 map[string]any{"type": "string", "enum": []string{"transaction", "question", "other"}},
		"query":                  querySchema,
		"is_transaction":         map[string]any{"type": "boolean"},
		"kind":                   map[string]any{"type": "string", "enum": []string{"expense", "income"}},
		"amount":                 map[string]any{"type": "string", "description": "valor como escrito, ex.: 45,90; vazio se não houver"},
		"date":                   map[string]any{"type": "string", "description": "AAAA-MM-DD"},
		"description":            map[string]any{"type": "string"},
		"category_tag":           map[string]any{"type": "string"},
		"account":                map[string]any{"type": "string"},
		"installments":           map[string]any{"type": "integer"},
		"amount_per_installment": map[string]any{"type": "boolean"},
	},
}

// Outcome é o que o texto livre virou: um lançamento pendente ou uma pergunta (ADR 0013 §4).
type Outcome struct {
	Tx       TxView
	Question *Question // não nil: é uma pergunta, e Tx fica vazio
}

// Interpret extrai um lançamento do texto e o grava como pendente. Uma pergunta devolve
// ErrNotATransaction (use Understand para tratar perguntas).
func (f *FreeText) Interpret(ctx context.Context, text string) (TxView, error) {
	o, err := f.interpret(ctx, text, SourceText)
	if err == nil && o.Question != nil {
		err = ErrNotATransaction
	}
	return o.Tx, err
}

// Understand é o texto livre completo: lançamento pendente ou pergunta.
func (f *FreeText) Understand(ctx context.Context, text string) (Outcome, error) {
	return f.interpret(ctx, text, SourceText)
}

func (f *FreeText) interpret(ctx context.Context, text string, source Source) (Outcome, error) {
	text = strings.TrimSpace(text)
	if len([]rune(text)) > MaxFreeTextLen {
		return Outcome{}, ErrTextTooLong
	}

	system, err := f.prompt(ctx)
	if err != nil {
		return Outcome{}, err
	}
	var ex extraction
	err = f.ai.Structured(ctx, ai.Request{
		Purpose:         "extract_transaction",
		System:          system,
		User:            text,
		SchemaName:      "lancamento",
		Schema:          extractionSchema,
		MaxOutputTokens: 400,
	}, &ex)
	if err != nil {
		return Outcome{}, err
	}
	switch ex.Intent {
	case "question":
		q, err := f.question(ctx, ex.Query)
		if err != nil {
			return Outcome{}, err
		}
		return Outcome{Question: &q}, nil
	case "other":
		return Outcome{}, ErrNotATransaction
	}

	in, err := f.validate(ex, MaxPastDays)
	if err != nil {
		return Outcome{}, err
	}
	in.Source = source
	v, err := f.ledger.Add(ctx, in)
	return Outcome{Tx: v}, err
}

// validate confere cada campo da IA e monta a entrada do lançamento.
func (f *FreeText) validate(ex extraction, maxPastDays int) (AddInput, error) {
	if !ex.IsTransaction {
		return AddInput{}, ErrNotATransaction
	}
	kind := Kind(ex.Kind)
	if kind != KindExpense && kind != KindIncome {
		return AddInput{}, fmt.Errorf("%w: kind %q", ai.ErrInvalidOutput, ex.Kind)
	}
	if strings.TrimSpace(ex.Amount) == "" {
		return AddInput{}, ErrMissingAmount
	}
	cents, err := money.Parse(ex.Amount)
	if err != nil {
		return AddInput{}, ErrMissingAmount
	}

	n := 1
	if ex.Installments > 1 {
		n = ex.Installments
		if n > MaxInstallments {
			return AddInput{}, ErrInstallments
		}
		if kind != KindExpense {
			n = 1 // receita parcelada não existe aqui: fica à vista e o cartão mostra
		}
		if ex.PerInstallment && n > 1 {
			if cents > money.MaxCents/int64(n) {
				return AddInput{}, ErrMissingAmount
			}
			cents *= int64(n) // a multiplicação é do código, não da IA
		}
	}

	desc := []rune(strings.Join(strings.Fields(ex.Description), " "))
	if len(desc) > MaxDescriptionLen {
		desc = desc[:MaxDescriptionLen]
	}

	return AddInput{
		Kind:             kind,
		AmountCents:      cents,
		Description:      string(desc),
		SuggestedTag:     strings.TrimPrefix(strings.TrimSpace(ex.CategoryTag), "#"),
		SuggestedAccount: strings.TrimPrefix(strings.TrimSpace(ex.Account), "@"),
		Source:           SourceText,
		OccurredAt:       f.occurredAt(ex.Date, maxPastDays),
		Pending:          true,
		Installments:     n,
	}, nil
}

// occurredAt: hoje → agora; outro dia válido → meio-dia daquele dia (longe da virada do dia);
// data inválida, futura ou antes de hoje − maxPastDays → agora (o cartão mostra a data).
func (f *FreeText) occurredAt(date string, maxPastDays int) time.Time {
	now := f.now().In(f.loc)
	d, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(date), f.loc)
	if err != nil {
		return now
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, f.loc)
	if d.After(today) || d.Before(today.AddDate(0, 0, -maxPastDays)) || d.Equal(today) {
		return now
	}
	return d.Add(12 * time.Hour)
}

var weekdaysPT = [...]string{"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado"}

// prompt monta as instruções: data de hoje, as categorias e os nomes das contas. Nada além
// disso sai do sistema junto com o texto do usuário (ADR 0008 §4, ampliada pela ADR 0010 §6).
func (f *FreeText) prompt(ctx context.Context) (string, error) {
	now := f.now().In(f.loc)
	var b strings.Builder
	fmt.Fprintf(&b, `Você extrai lançamentos financeiros de mensagens em português do Brasil.
Hoje é %s, %s.

Campos:
- is_transaction: true só se a mensagem conta um gasto/pagamento/compra (expense) ou um recebimento (income) de dinheiro. Perguntas, saudações e outros assuntos: false.
- kind: "expense" para gasto, compra, pagamento; "income" para salário, recebimento, venda, reembolso recebido.
- amount: o valor exatamente como escrito na mensagem (ex.: "45,90", "1.200", "35"). Não faça contas nem converta. Vazio se não houver valor.
- date: AAAA-MM-DD. Resolva "hoje", "ontem", "anteontem", dias da semana (o mais recente no passado) e "dia 15" (no passado). Sem data na mensagem: hoje.
- description: curta (até 60 caracteres): o estabelecimento ou o que foi comprado, sem valor e sem data. Ex.: "ifood", "uber", "mercado", "freela do site".
- category_tag: a tag de uma categoria da lista do mesmo tipo (kind). Prefira a subcategoria mais específica. Se nenhuma servir: "outros".
- installments: número de parcelas se a mensagem falar em parcelamento ("em 10x", "10 vezes", "parcelei em 3"); senão 1.
- amount_per_installment: true só se o valor escrito for o de cada parcela ("10x de 300"); false se for o total ("3000 em 10x") ou à vista.
- account: a tag da conta da lista de contas, só se a mensagem citar a conta ou o cartão ("no nubank", "no crédito do inter"). Se não citar: vazio.
- intent: "transaction" se a mensagem registra um gasto ou recebimento; "question" se pergunta sobre os gastos ou receitas já registrados ("quanto gastei com uber esse mês?", "quanto recebi em novembro?", "meus gastos com mercado"); "other" para o resto. Com "question", is_transaction = false e os campos do lançamento ficam vazios.
- query: preencha só com intent = "question"; senão, deixe os textos vazios e metric = "total", kind = "expense".
  - metric: "total" (quanto), "count" (quantas vezes), "by_category" (em que gastei, por categoria), "list" (quais foram, mostrar os lançamentos).
  - kind: "expense" para gastos, "income" para receitas.
  - from e to: AAAA-MM-DD, os dois incluídos. Resolva "esse mês" (do dia 1 até hoje), "mês passado", "semana passada", "ontem", "em novembro", "este ano". Sem período na pergunta: do dia 1 deste mês até hoje.
  - category_tag: a tag de uma categoria da lista, só se a pergunta citar uma categoria ("alimentação", "transporte", "lazer"). Senão: vazio.
  - text: o nome de um estabelecimento, serviço ou item citado ("uber", "ifood", "netflix", "padaria"), em minúsculas, para procurar na descrição. Senão: vazio.
  - account: a tag da conta, só se a pergunta citar a conta ou o cartão. Senão: vazio.
`, weekdaysPT[now.Weekday()], now.Format("2006-01-02"))
	if err := f.writeLists(ctx, &b); err != nil {
		return "", err
	}
	return b.String(), nil
}

// writeLists escreve as categorias e as contas (tag: nome) no prompt.
func (f *FreeText) writeLists(ctx context.Context, b *strings.Builder) error {

	for _, sec := range []struct {
		title string
		kind  Kind
	}{{"Categorias de despesa (expense)", KindExpense}, {"Categorias de receita (income)", KindIncome}} {
		cats, err := f.ledger.Categories(ctx, sec.kind)
		if err != nil {
			return err
		}
		fmt.Fprintf(b, "\n%s, no formato tag: nome:\n", sec.title)
		for _, c := range cats {
			name := c.Name
			if c.Parent != "" {
				name = c.Parent + " > " + c.Name
			}
			fmt.Fprintf(b, "- %s: %s\n", c.Tag, name)
		}
	}
	accs, err := f.ledger.Accounts(ctx)
	if err != nil {
		return err
	}
	b.WriteString("\nContas, no formato tag: nome (tipo):\n")
	for _, a := range accs {
		fmt.Fprintf(b, "- %s: %s (%s)\n", a.Tag, a.Name, accountKindPT[a.Type])
	}
	return nil
}

var accountKindPT = map[AccountType]string{
	AccountChecking: "conta corrente", AccountWallet: "carteira", AccountSavings: "poupança", AccountCard: "cartão de crédito",
}
