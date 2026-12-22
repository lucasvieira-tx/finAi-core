package telegram

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestDashboardCommand(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		d, c, _ := newTestDispatcher()
		RegisterDashboard(d, DashboardOptions{URL: "http://127.0.0.1:8080/painel?t=abc&x=1", FixedToken: fixed})
		d.Dispatch(t.Context(), msg(1, "/painel"))
		out := c.all()
		if len(out) != 1 {
			t.Fatalf("saída: %+v", out)
		}
		text := out[0].Reply.Text
		for _, w := range []string{`<a href="http://127.0.0.1:8080/painel?t=abc&amp;x=1">`, "<code>http://127.0.0.1:8080/painel?t=abc&amp;x=1</code>", "túnel SSH"} {
			if !strings.Contains(text, w) {
				t.Errorf("faltou %q em %q", w, text)
			}
		}
		if fixed != strings.Contains(text, "fixo") {
			t.Errorf("fixo=%v: %q", fixed, text)
		}
	}
}

type fakePanel struct {
	month   time.Time
	summary bool
	calls   int
}

func (f *fakePanel) RenderFile(_ context.Context, m time.Time, summary bool) ([]byte, error) {
	f.month, f.summary = m, summary
	f.calls++
	return []byte("<!doctype html>"), nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time           { return c.t }
func (c fixedClock) Location() *time.Location { return c.t.Location() }

func TestDashboardFile(t *testing.T) {
	sp, _ := time.LoadLocation("America/Sao_Paulo")
	clock := fixedClock{time.Date(2026, 12, 22, 10, 0, 0, 0, sp)}
	cases := []struct {
		text    string
		month   string
		summary bool
		name    string
	}{
		{"/painel arquivo", "2026-12", false, "finai-painel-2026-12.html"},
		{"/painel arquivo mês passado", "2026-11", false, "finai-painel-2026-11.html"},
		{"/painel arquivo 03/2026 resumido", "2026-03", true, "finai-painel-2026-03-resumido.html"},
		{"/painel arquivo resumido", "2026-12", true, "finai-painel-2026-12-resumido.html"},
	}
	for _, tc := range cases {
		d, c, _ := newTestDispatcher()
		p := &fakePanel{}
		RegisterDashboard(d, DashboardOptions{URL: "http://127.0.0.1:8080/painel?t=x", File: p, Clock: clock})
		d.Dispatch(t.Context(), msg(1, tc.text))
		out := c.all()
		if len(out) != 1 || out[0].Kind != "document" || p.month.Format("2006-01") != tc.month || p.summary != tc.summary || out[0].Doc.Name != tc.name {
			t.Errorf("%s: %+v %v %v", tc.text, out, p.month, p.summary)
			continue
		}
		if tc.summary != strings.Contains(out[0].Doc.Caption, "resumida") {
			t.Errorf("%s: legenda %q", tc.text, out[0].Doc.Caption)
		}
	}

	d, c, _ := newTestDispatcher()
	p := &fakePanel{}
	RegisterDashboard(d, DashboardOptions{URL: "http://x", File: p, Clock: clock})
	d.Dispatch(t.Context(), msg(1, "/painel"))
	if b := c.all()[0].Reply.Buttons; len(b) != 1 || b[0][0].Data != "pnl:2612" || b[0][1].Data != "pnl:2612r" {
		t.Fatalf("botões: %+v", b)
	}
	d.Dispatch(t.Context(), cb(2, "pnl:2611r"))
	if p.calls != 1 || p.month.Format("2006-01") != "2026-11" || !p.summary {
		t.Errorf("botão: %v %v", p.month, p.summary)
	}
	for i, bad := range []string{"/painel arquivo xyz", "/painel outro"} {
		d.Dispatch(t.Context(), msg(int64(3+i), bad))
	}
	d.Dispatch(t.Context(), cb(9, "pnl:2613"))
	if p.calls != 1 {
		t.Error("entrada inválida gerou arquivo")
	}
}
