package telegram

import (
	"strings"
	"testing"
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
