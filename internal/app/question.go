package app

import (
	"context"
	"strings"
	"time"
)

// Métricas de uma pergunta (ADR 0013 §4).
const (
	MetricTotal      = "total"
	MetricCount      = "count"
	MetricByCategory = "by_category"
	MetricList       = "list"
)

// Question é uma pergunta em linguagem natural já validada: o filtro que o código vai
// consultar. A IA nunca vê o resultado.
type Question struct {
	Filter Filter
	Metric string
	Notes  []string // avisos do que foi ignorado ("não achei a categoria #x")
}

type queryExtraction struct {
	Metric      string `json:"metric"`
	Kind        string `json:"kind"`
	From        string `json:"from"`
	To          string `json:"to"`
	CategoryTag string `json:"category_tag"`
	Account     string `json:"account"`
	Text        string `json:"text"`
}

var querySchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"metric", "kind", "from", "to", "category_tag", "account", "text"},
	"properties": map[string]any{
		"metric":       map[string]any{"type": "string", "enum": []string{MetricTotal, MetricCount, MetricByCategory, MetricList}},
		"kind":         map[string]any{"type": "string", "enum": []string{"expense", "income"}},
		"from":         map[string]any{"type": "string", "description": "AAAA-MM-DD"},
		"to":           map[string]any{"type": "string", "description": "AAAA-MM-DD"},
		"category_tag": map[string]any{"type": "string"},
		"account":      map[string]any{"type": "string"},
		"text":         map[string]any{"type": "string"},
	},
}

// question valida cada campo da consulta da IA (ADR 0013 §4). Nada aqui é erro para o
// usuário: o que não vale é ignorado e vira um aviso.
func (f *FreeText) question(ctx context.Context, q queryExtraction) (Question, error) {
	out := Question{Metric: q.Metric}
	switch q.Metric {
	case MetricTotal, MetricCount, MetricByCategory, MetricList:
	default:
		out.Metric = MetricTotal
	}
	fl := Filter{Kind: KindExpense}
	if Kind(q.Kind) == KindIncome {
		fl.Kind = KindIncome
	}

	now := f.now()
	p, note := questionPeriod(q.From, q.To, now, f.loc)
	fl.Period = p
	if note != "" {
		out.Notes = append(out.Notes, note)
	}

	if tag := strings.TrimPrefix(strings.TrimSpace(q.CategoryTag), "#"); tag != "" {
		id, name, err := f.ledger.resolveFilterTag(ctx, fl.Kind, tag)
		if err == nil {
			fl.CategoryID, fl.Category = id, name
		} else {
			out.Notes = append(out.Notes, "não achei a categoria #"+tag+", mostrei todas")
		}
	}
	if acc := strings.TrimPrefix(strings.TrimSpace(q.Account), "@"); acc != "" {
		a, err := f.ledger.ResolveAccount(ctx, acc)
		if err == nil {
			fl.AccountID, fl.Account = a.ID, a.Name
		} else {
			out.Notes = append(out.Notes, "não achei a conta @"+acc+", mostrei todas")
		}
	}
	text := []rune(strings.Join(strings.Fields(strings.Trim(q.Text, "#@ ")), " "))
	if len(text) > MaxQueryText {
		text = text[:MaxQueryText]
	}
	fl.Text = string(text)
	out.Filter = fl
	return out, nil
}

// questionPeriod valida as datas da IA: inválidas viram o mês atual; invertidas são trocadas;
// o futuro é cortado; mais de 2 anos fica nos 2 anos mais recentes.
func questionPeriod(from, to string, now time.Time, loc *time.Location) (Period, string) {
	month := MonthPeriod(now, now, loc)
	a, errA := time.ParseInLocation("2006-01-02", strings.TrimSpace(from), loc)
	b, errB := time.ParseInLocation("2006-01-02", strings.TrimSpace(to), loc)
	if errA != nil || errB != nil || a.Year() < 2000 {
		return month, ""
	}
	if b.Before(a) {
		a, b = b, a
	}
	p := cut(Period{From: a, To: b.AddDate(0, 0, 1)}, now, loc)
	if !p.From.Before(p.To) {
		return month, ""
	}
	if p.Days() > MaxPeriodDays {
		p.From = p.To.AddDate(0, 0, -MaxPeriodDays)
		return p, "limitei a 2 anos"
	}
	return p, ""
}
