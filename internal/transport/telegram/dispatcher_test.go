package telegram

import (
	"context"
	"strings"
	"testing"
	"time"
)

const owner = int64(7)

func newTestDispatcher() (*Dispatcher, *fakeClient, *fakeMarker) {
	m := &fakeMarker{}
	c := &fakeClient{}
	d := NewDispatcher(owner, m, quiet)
	d.SetClient(c)
	return d, c, m
}

func msg(id int64, text string) Request {
	cmd, args := splitCommand(text)
	return Request{UpdateID: id, UserID: owner, ChatID: 99, MessageID: 1, Text: text, Command: cmd, Args: args}
}

func TestIgnoresUnauthorizedUser(t *testing.T) {
	d, c, m := newTestDispatcher()
	called := false
	d.HandleCommand(Command{Name: "saldo", Handler: func(context.Context, *Ctx) error { called = true; return nil }})

	req := msg(1, "/saldo")
	req.UserID = 666
	d.Dispatch(t.Context(), req)

	if called || len(c.all()) != 0 || len(m.seen) != 0 {
		t.Errorf("usuário não autorizado foi atendido: called=%v out=%v seen=%v", called, c.all(), m.seen)
	}
}

func TestSkipsDuplicateUpdate(t *testing.T) {
	d, _, _ := newTestDispatcher()
	calls := 0
	d.HandleCommand(Command{Name: "gasto", Handler: func(context.Context, *Ctx) error { calls++; return nil }})

	d.Dispatch(t.Context(), msg(1, "/gasto 10 pão"))
	d.Dispatch(t.Context(), msg(1, "/gasto 10 pão")) // reentrega do mesmo update
	d.Dispatch(t.Context(), msg(2, "/gasto 10 pão")) // update novo

	if calls != 2 {
		t.Errorf("handler chamado %d vezes, quer 2", calls)
	}
}

func TestRoutesCommandWithArgs(t *testing.T) {
	d, c, _ := newTestDispatcher()
	d.HandleCommand(Command{Name: "eco", Handler: func(ctx context.Context, cx *Ctx) error {
		return cx.Reply(ctx, Reply{Text: "eco: " + cx.Args})
	}})
	d.Dispatch(t.Context(), msg(1, "/Eco@finai_bot  olá mundo"))

	out := c.all()
	if len(out) != 1 || out[0].ChatID != 99 || out[0].Reply.Text != "eco: olá mundo" {
		t.Errorf("saída inesperada: %+v", out)
	}
}

func TestUnknownCommandAndFreeText(t *testing.T) {
	d, c, _ := newTestDispatcher()
	d.Dispatch(t.Context(), msg(1, "/naoexiste"))
	d.Dispatch(t.Context(), msg(2, "gastei 45 no ifood"))

	out := c.all()
	if len(out) != 2 || out[0].Reply.Text != MsgUnknownCommand || out[1].Reply.Text != MsgFreeText {
		t.Errorf("saída inesperada: %+v", out)
	}
}

func TestHandlerErrors(t *testing.T) {
	d, c, _ := newTestDispatcher()
	d.HandleCommand(Command{Name: "interno", Handler: func(context.Context, *Ctx) error { return errBoom }})
	d.HandleCommand(Command{Name: "usuario", Handler: func(context.Context, *Ctx) error { return Userf("Valor inválido: %q", "abc") }})
	d.HandleCommand(Command{Name: "panico", Handler: func(context.Context, *Ctx) error { panic("ops") }})

	d.Dispatch(t.Context(), msg(1, "/interno"))
	d.Dispatch(t.Context(), msg(2, "/usuario"))
	d.Dispatch(t.Context(), msg(3, "/panico")) // não pode derrubar o processo

	out := c.all()
	want := []string{MsgInternalError, `Valor inválido: "abc"`, MsgInternalError}
	if len(out) != len(want) {
		t.Fatalf("saída inesperada: %+v", out)
	}
	for i, w := range want {
		if out[i].Reply.Text != w {
			t.Errorf("resposta %d = %q, quer %q", i, out[i].Reply.Text, w)
		}
	}
}

func TestMarkerFailureRepliesError(t *testing.T) {
	d, c, m := newTestDispatcher()
	m.err = errBoom
	called := false
	d.HandleCommand(Command{Name: "saldo", Handler: func(context.Context, *Ctx) error { called = true; return nil }})
	d.Dispatch(t.Context(), msg(1, "/saldo"))

	if called {
		t.Error("handler não deveria rodar se a idempotência falhou")
	}
	if out := c.all(); len(out) != 1 || out[0].Reply.Text != MsgInternalError {
		t.Errorf("saída inesperada: %+v", out)
	}
}

func cb(id int64, data string) Request {
	return Request{UpdateID: id, UserID: owner, ChatID: 99, MessageID: 5, CallbackID: "cb", CallbackData: data}
}

func TestCallbacks(t *testing.T) {
	d, c, _ := newTestDispatcher()
	d.HandleCallback("extrato", func(ctx context.Context, cx *Ctx) error {
		return cx.Edit(ctx, Reply{Text: "página " + strings.TrimPrefix(cx.CallbackData, "extrato:")})
	})
	d.HandleCallback("toast", func(ctx context.Context, cx *Ctx) error { return cx.Answer(ctx, "feito") })

	d.Dispatch(t.Context(), cb(1, "extrato:2"))
	d.Dispatch(t.Context(), cb(2, "toast"))
	d.Dispatch(t.Context(), cb(3, "sumiu:1"))

	out := c.all()
	// extrato: edita + answer automático; toast: só o answer do handler; desconhecido: answer com aviso
	if len(out) != 4 {
		t.Fatalf("saída inesperada: %+v", out)
	}
	if out[0].Kind != "edit" || out[0].MessageID != 5 || out[0].Reply.Text != "página 2" {
		t.Errorf("edit inesperado: %+v", out[0])
	}
	if out[1].Kind != "answer" || out[1].Text != "" {
		t.Errorf("faltou o answer automático: %+v", out[1])
	}
	if out[2].Kind != "answer" || out[2].Text != "feito" {
		t.Errorf("answer do handler: %+v", out[2])
	}
	if out[3].Kind != "answer" || !strings.Contains(out[3].Text, "não está mais disponível") {
		t.Errorf("callback desconhecido: %+v", out[3])
	}
}

func TestCallbackErrorAnswersWithMessage(t *testing.T) {
	d, c, _ := newTestDispatcher()
	d.HandleCallback("x", func(context.Context, *Ctx) error { return Userf("Já foi desfeito.") })
	d.Dispatch(t.Context(), cb(1, "x:1"))
	if out := c.all(); len(out) != 1 || out[0].Kind != "answer" || out[0].Text != "Já foi desfeito." {
		t.Errorf("saída inesperada: %+v", out)
	}
}

func TestDuplicateRegistrationPanics(t *testing.T) {
	d, _, _ := newTestDispatcher()
	d.HandleCommand(Command{Name: "a", Handler: func(context.Context, *Ctx) error { return nil }})
	defer func() {
		if recover() == nil {
			t.Error("registro duplicado deveria entrar em pânico")
		}
	}()
	d.HandleCommand(Command{Name: "a", Handler: func(context.Context, *Ctx) error { return nil }})
}

func TestStartAndHelp(t *testing.T) {
	d, c, _ := newTestDispatcher()
	d.HandleCommand(Command{Name: "saldo", Description: "Mostra o saldo", Usage: "/saldo", Handler: func(context.Context, *Ctx) error { return nil }})
	RegisterBasic(d, "0.3.0")

	d.Dispatch(t.Context(), msg(1, "/start"))
	d.Dispatch(t.Context(), msg(2, "/ajuda"))

	out := c.all()
	if len(out) != 2 {
		t.Fatalf("saída inesperada: %+v", out)
	}
	if !strings.Contains(out[0].Reply.Text, "v0.3.0") || !strings.Contains(out[0].Reply.Text, "/saldo") {
		t.Errorf("/start: %q", out[0].Reply.Text)
	}
	if strings.Contains(out[1].Reply.Text, "/start") || !strings.Contains(out[1].Reply.Text, "/ajuda") || !strings.Contains(out[1].Reply.Text, "Mostra o saldo") {
		t.Errorf("/ajuda: %q", out[1].Reply.Text)
	}
}

func TestRateLimitMessages(t *testing.T) {
	d, c, m := newTestDispatcher()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	d.now = func() time.Time { return now }
	d.SetRateLimit(3)
	calls := 0
	d.HandleCommand(Command{Name: "saldo", Handler: func(context.Context, *Ctx) error { calls++; return nil }})
	d.HandleCallback("x", func(context.Context, *Ctx) error { calls++; return nil })

	for i := range 6 {
		d.Dispatch(t.Context(), msg(int64(i+1), "/saldo"))
	}
	d.Dispatch(t.Context(), cb(7, "x:1"))
	if calls != 3 {
		t.Errorf("handlers chamados = %d, quer 3", calls)
	}
	out := c.all()
	if len(out) != 2 || out[0].Kind != "send" || out[0].Reply.Text != MsgRateLimited ||
		out[1].Kind != "answer" || out[1].Text != MsgRateLimited {
		t.Errorf("deveria avisar uma vez por mensagem e sempre no botão: %+v", out)
	}
	if len(m.seen) != 3 {
		t.Errorf("os ignorados não são marcados como processados: %v", m.seen)
	}

	now = now.Add(time.Minute)
	d.Dispatch(t.Context(), msg(8, "/saldo"))
	if calls != 4 {
		t.Errorf("minuto seguinte deveria atender: calls=%d", calls)
	}
	// nova rajada avisa de novo
	for i := range 3 {
		d.Dispatch(t.Context(), msg(int64(9+i), "/saldo"))
	}
	if n := len(c.all()); n != 3 {
		t.Errorf("nova rajada deveria avisar de novo: %+v", c.all())
	}
}

func TestToastText(t *testing.T) {
	if got := toastText("ok"); got != "ok" {
		t.Errorf("curto: %q", got)
	}
	long := "Vou lembrar disso para \"" + strings.Repeat("ã", 200) + "\"."
	got := toastText(long)
	if n := len([]rune(got)); n != MaxToastLen || !strings.HasSuffix(got, "…") {
		t.Errorf("longo: %d caracteres, %q", n, got[len(got)-10:])
	}
}

func TestIgnoresGroupChats(t *testing.T) {
	d, c, m := newTestDispatcher()
	called := false
	d.HandleCommand(Command{Name: "saldo", Handler: func(context.Context, *Ctx) error { called = true; return nil }})
	req := msg(1, "/saldo")
	req.Group = true // o dono, mas num grupo
	d.Dispatch(t.Context(), req)
	if called || len(c.all()) != 0 || len(m.seen) != 0 {
		t.Errorf("mensagem em grupo foi atendida: called=%v out=%v", called, c.all())
	}
}
