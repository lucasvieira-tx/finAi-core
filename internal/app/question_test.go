package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

func questionOut(metric, kind, from, to, tag, account, text string) map[string]any {
	return map[string]any{
		"intent": "question", "is_transaction": false, "kind": "expense", "amount": "", "date": "", "description": "",
		"category_tag": "", "account": "", "installments": 1, "amount_per_installment": false,
		"query": map[string]any{"metric": metric, "kind": kind, "from": from, "to": to, "category_tag": tag, "account": account, "text": text},
	}
}

func TestUnderstandQuestion(t *testing.T) {
	ft, l, f, now := newFreeText(t)
	day := func(d int) string { return now.AddDate(0, 0, d).Format("2006-01-02") }

	f.out = questionOut("total", "expense", day(-10), day(0), "", "", "  Uber ")
	o, err := ft.Understand(t.Context(), "quanto gastei com uber nos últimos 10 dias?")
	if err != nil || o.Question == nil {
		t.Fatalf("%v %+v", err, o)
	}
	q := o.Question
	if q.Metric != app.MetricTotal || q.Filter.Kind != app.KindExpense || q.Filter.Text != "Uber" || len(q.Notes) != 0 || q.Filter.Period.Days() != 11 {
		t.Errorf("pergunta: %+v", q)
	}
	if !strings.Contains(f.last.System, "intent") || f.last.Schema["required"].([]string)[0] != "intent" {
		t.Error("prompt/schema sem intent")
	}
	if bal := balance(t, l); bal != 0 {
		t.Error("pergunta não pode gravar lançamento")
	}

	// categoria e conta inexistentes viram aviso; datas invertidas e futuras são corrigidas
	f.out = questionOut("by_category", "income", day(5), day(-3), "naoexiste", "fantasma", "")
	o, _ = ft.Understand(t.Context(), "?")
	q = o.Question
	if q.Metric != app.MetricByCategory || q.Filter.Kind != app.KindIncome || q.Filter.CategoryID != 0 || len(q.Notes) != 2 || q.Filter.Period.Days() != 4 {
		t.Errorf("avisos/datas: %+v", q)
	}

	// categoria válida; período inválido vira o mês atual; métrica desconhecida vira total
	f.out = questionOut("media", "expense", "ontem", "", "#alimentacao", "", strings.Repeat("x", 60))
	o, _ = ft.Understand(t.Context(), "?")
	q = o.Question
	month := app.MonthPeriod(now, now, sp)
	if q.Metric != app.MetricTotal || q.Filter.Category != "Alimentação" || !q.Filter.Period.From.Equal(month.From) || len([]rune(q.Filter.Text)) != app.MaxQueryText {
		t.Errorf("validação: %+v", q)
	}

	// mais de 2 anos: limita e avisa
	f.out = questionOut("list", "expense", "2001-01-01", day(0), "", "", "")
	o, _ = ft.Understand(t.Context(), "?")
	if q = o.Question; q.Filter.Period.Days() != app.MaxPeriodDays || len(q.Notes) != 1 || q.Metric != app.MetricList {
		t.Errorf("2 anos: %+v", q)
	}

	// Interpret (só lançamentos) continua recusando perguntas; intent other também
	if _, err := ft.Interpret(t.Context(), "?"); !errors.Is(err, app.ErrNotATransaction) {
		t.Errorf("Interpret: %v", err)
	}
	f.out = questionOut("total", "expense", "", "", "", "", "")
	f.out["intent"] = "other"
	if _, err := ft.Understand(t.Context(), "bom dia"); !errors.Is(err, app.ErrNotATransaction) {
		t.Errorf("other: %v", err)
	}
}
