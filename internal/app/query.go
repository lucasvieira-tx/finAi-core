package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// MaxQueryText limita o texto procurado na descrição (ADR 0013 §4).
const MaxQueryText = 40

// ErrQueryText: texto de busca longo demais.
var ErrQueryText = fmt.Errorf("texto de busca com mais de %d caracteres", MaxQueryText)

// QueryStore são as consultas da Fase 6 (ADR 0013).
type QueryStore interface {
	SumFiltered(ctx context.Context, arg sqlcgen.SumFilteredParams) (sqlcgen.SumFilteredRow, error)
	CountPending(ctx context.Context) (int64, error)
	SumFilteredByCategory(ctx context.Context, arg sqlcgen.SumFilteredByCategoryParams) ([]sqlcgen.SumFilteredByCategoryRow, error)
	ListFilteredViews(ctx context.Context, arg sqlcgen.ListFilteredViewsParams) ([]sqlcgen.ListFilteredViewsRow, error)
	ListExportRows(ctx context.Context, arg sqlcgen.ListExportRowsParams) ([]sqlcgen.ListExportRowsRow, error)
	SumByMonth(ctx context.Context, arg sqlcgen.SumByMonthParams) ([]sqlcgen.SumByMonthRow, error)
	ListLargestExpenses(ctx context.Context, arg sqlcgen.ListLargestExpensesParams) ([]sqlcgen.ListLargestExpensesRow, error)
}

// Filter é uma consulta: período e filtros opcionais (zero = todos). Só confirmados e já
// ocorridos entram.
type Filter struct {
	Period     Period
	Kind       Kind   // "" = todos (inclui transferências)
	CategoryID int64  // a categoria e as subcategorias dela
	AccountID  int64  // como origem ou destino
	Text       string // procurado na descrição, sem diferenciar maiúsculas nem acentos

	// Só para exibir (preenchidos por ParseFilter):
	Category string
	Account  string
}

// Totals é a soma e a quantidade de lançamentos.
type Totals struct {
	Cents int64
	Count int64
}

// CategoryTotal é o total de uma categoria (ID 0 = sem categoria).
type CategoryTotal struct {
	ID    int64
	Name  string
	Cents int64
	Count int64
}

// Summary é o resultado do /gastos e do /receitas.
type Summary struct {
	Filter     Filter
	Total      Totals
	Previous   Totals
	PrevPeriod Period
	Categories []CategoryTotal // maior primeiro; por raiz, ou por subcategoria se filtrou categoria
}

// ParseFilter lê os argumentos de /gastos, /receitas e /extrato: "[período] [#categoria]
// [@conta] [texto]". O período pode vir no começo ou no fim; o que sobra é o texto.
func (l *Ledger) ParseFilter(ctx context.Context, kind Kind, args string) (Filter, error) {
	f := Filter{Kind: kind}
	var words []string
	var tag, acc string
	for _, w := range strings.Fields(args) {
		switch {
		case len(w) > 1 && w[0] == '#' && tag == "":
			tag = w[1:]
		case len(w) > 1 && w[0] == '@' && acc == "":
			acc = w[1:]
		default:
			words = append(words, w)
		}
	}
	if tag != "" {
		id, name, err := l.resolveFilterTag(ctx, kind, tag)
		if err != nil {
			return Filter{}, err
		}
		f.CategoryID, f.Category = id, name
	}
	if acc != "" {
		a, err := l.ResolveAccount(ctx, acc)
		if err != nil {
			return Filter{}, err
		}
		f.AccountID, f.Account = a.ID, a.Name
	}

	now := l.now()
	var err error
	if f.Period, words, err = splitPeriod(words, now, l.loc); err != nil {
		return Filter{}, err
	}
	if f.Period.From.IsZero() {
		if f.Period, err = ParsePeriod("", now, l.loc); err != nil {
			return Filter{}, err
		}
	}
	text := strings.Join(words, " ")
	if len([]rune(text)) > MaxQueryText {
		return Filter{}, ErrQueryText
	}
	f.Text = text
	return f, nil
}

// splitPeriod acha o período no começo ou no fim das palavras (o trecho mais longo que for um
// período válido). Um período que dá erro de tamanho ou futuro ainda conta como período: o
// erro aparece para o usuário em vez de virar texto de busca.
func splitPeriod(words []string, now time.Time, loc *time.Location) (Period, []string, error) {
	for n := min(len(words), 5); n >= 1; n-- {
		for _, start := range []int{0, len(words) - n} {
			p, err := ParsePeriod(strings.Join(words[start:start+n], " "), now, loc)
			if errors.Is(err, ErrPeriodTooLong) || errors.Is(err, ErrPeriodFuture) || errors.Is(err, ErrPeriodReversed) {
				return Period{}, nil, err
			}
			if err == nil {
				rest := append(append([]string{}, words[:start]...), words[start+n:]...)
				return p, rest, nil
			}
		}
	}
	return Period{}, words, nil
}

// resolveFilterTag acha a #categoria no tipo dado ou, sem tipo, em despesas e depois receitas.
func (l *Ledger) resolveFilterTag(ctx context.Context, kind Kind, tag string) (int64, string, error) {
	kinds := []Kind{kind}
	if kind == "" {
		kinds = []Kind{KindExpense, KindIncome}
	}
	var firstErr error
	for _, k := range kinds {
		cats, err := l.store.ListActiveCategories(ctx, string(k))
		if err != nil {
			return 0, "", fmt.Errorf("app: categorias: %w", err)
		}
		id, err := matchTag(cats, k, tag)
		if err == nil {
			for _, c := range cats {
				if c.ID == *id {
					return c.ID, c.Name, nil
				}
			}
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return 0, "", firstErr
}

func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func optID(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

// likeText normaliza o texto como a query (minúsculas, sem acento) e escapa %, _ e \.
func likeText(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		r = unaccent(r)
		if r == '%' || r == '_' || r == '\\' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	return &out
}

func sumParams(f Filter, p Period) sqlcgen.SumFilteredParams {
	return sqlcgen.SumFilteredParams{
		PeriodFrom: p.From.UTC(), PeriodTo: p.To.UTC(), Kind: optStr(string(f.Kind)),
		CategoryID: optID(f.CategoryID), AccountID: optID(f.AccountID), Text: likeText(f.Text),
	}
}

// Sum soma os lançamentos do filtro no período dado.
func (l *Ledger) Sum(ctx context.Context, f Filter, p Period) (Totals, error) {
	r, err := l.store.SumFiltered(ctx, sumParams(f, p))
	if err != nil {
		return Totals{}, fmt.Errorf("app: somando: %w", err)
	}
	return Totals{Cents: r.Cents, Count: r.Count}, nil
}

// ByCategory soma por categoria raiz; com f.CategoryID, por subcategoria (a raiz filtrada
// aparece com o próprio nome).
func (l *Ledger) ByCategory(ctx context.Context, f Filter, p Period) ([]CategoryTotal, error) {
	s := sumParams(f, p)
	rows, err := l.store.SumFilteredByCategory(ctx, sqlcgen.SumFilteredByCategoryParams(s))
	if err != nil {
		return nil, fmt.Errorf("app: somando por categoria: %w", err)
	}
	byID := map[int64]*CategoryTotal{}
	var out []*CategoryTotal
	for _, r := range rows {
		id, name := int64(0), "Sem categoria"
		if r.CategoryID != nil {
			id, name = *r.CategoryID, deref(r.CategoryName)
			if f.CategoryID == 0 && r.ParentID != nil {
				id, name = *r.ParentID, deref(r.ParentName)
			}
		}
		ct, ok := byID[id]
		if !ok {
			ct = &CategoryTotal{ID: id, Name: name}
			byID[id] = ct
			out = append(out, ct)
		}
		ct.Cents += r.Cents
		ct.Count += r.Count
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Cents > out[j].Cents })
	res := make([]CategoryTotal, len(out))
	for i, c := range out {
		res[i] = *c
	}
	return res, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Summarize monta o /gastos ou o /receitas: total, período anterior e categorias.
func (l *Ledger) Summarize(ctx context.Context, f Filter) (Summary, error) {
	total, err := l.Sum(ctx, f, f.Period)
	if err != nil {
		return Summary{}, err
	}
	prev := f.Period.Previous(l.loc)
	prevTotal, err := l.Sum(ctx, f, prev)
	if err != nil {
		return Summary{}, err
	}
	cats, err := l.ByCategory(ctx, f, f.Period)
	if err != nil {
		return Summary{}, err
	}
	return Summary{Filter: f, Total: total, Previous: prevTotal, PrevPeriod: prev, Categories: cats}, nil
}

// Find lista os lançamentos do filtro, mais recentes primeiro. more indica se há outra página.
func (l *Ledger) Find(ctx context.Context, f Filter, page, size int) ([]TxView, bool, error) {
	s := sumParams(f, f.Period)
	rows, err := l.store.ListFilteredViews(ctx, sqlcgen.ListFilteredViewsParams{
		PeriodFrom: s.PeriodFrom, PeriodTo: s.PeriodTo, Kind: s.Kind, CategoryID: s.CategoryID, AccountID: s.AccountID, Text: s.Text,
		Lim: int32(size + 1), Off: int32(page * size), //nolint:gosec // páginas pequenas
	})
	if err != nil {
		return nil, false, fmt.Errorf("app: listando: %w", err)
	}
	more := len(rows) > size
	if more {
		rows = rows[:size]
	}
	out := make([]TxView, len(rows))
	for i, r := range rows {
		out[i] = view(r.ID, r.Kind, r.AmountCents, r.Description, r.OccurredAt, r.AccountName, r.TransferAccountName, r.CategoryName, r.ParentCategoryName)
		out[i].HasAttachment = r.HasAttachment
		if r.InstallmentN != nil && r.InstallmentTotal != nil {
			out[i].InstallmentN, out[i].InstallmentTotal = int(*r.InstallmentN), int(*r.InstallmentTotal)
		}
	}
	return out, more, nil
}

// Now devolve o relógio do Ledger (para rótulos de período).
func (l *Ledger) Now() time.Time { return l.now() }

// Location devolve o fuso do Ledger.
func (l *Ledger) Location() *time.Location { return l.loc }
