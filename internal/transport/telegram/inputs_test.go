package telegram

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/pgtest"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// memInputs é um InputStore em memória.
type memInputs struct {
	mu sync.Mutex
	m  map[[2]int64]sqlcgen.PendingInput
}

func (s *memInputs) CreatePendingInput(_ context.Context, p sqlcgen.CreatePendingInputParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[[2]int64]sqlcgen.PendingInput{}
	}
	s.m[[2]int64{p.ChatID, p.MessageID}] = sqlcgen.PendingInput{ChatID: p.ChatID, MessageID: p.MessageID,
		Action: p.Action, TargetID: p.TargetID, Payload: p.Payload, ExpiresAt: p.ExpiresAt}
	return nil
}

func (s *memInputs) GetPendingInput(_ context.Context, p sqlcgen.GetPendingInputParams) (sqlcgen.PendingInput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	in, ok := s.m[[2]int64{p.ChatID, p.MessageID}]
	if !ok {
		return in, pgx.ErrNoRows
	}
	return in, nil
}

func (s *memInputs) DeletePendingInput(_ context.Context, p sqlcgen.DeletePendingInputParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, [2]int64{p.ChatID, p.MessageID})
	return nil
}

func (s *memInputs) DeletePendingInputsByAction(_ context.Context, p sqlcgen.DeletePendingInputsByActionParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.m {
		if v.ChatID == p.ChatID && (v.Action == p.Action || v.ExpiresAt.Before(p.ExpiresAt)) {
			delete(s.m, k)
		}
	}
	return nil
}

func (s *memInputs) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

func reply(id int64, text string, to int) Request {
	r := msg(id, text)
	r.ReplyToMessageID = to
	return r
}

// askBot: /nome pergunta um nome; a resposta "erro" é inválida.
func askBot(t *testing.T, store InputStore) (*Dispatcher, *fakeClient, *time.Time, *[]string) {
	t.Helper()
	d, c, _ := newTestDispatcher()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	d.SetInputs(store, func() time.Time { return now })
	var got []string
	d.HandleCommand(Command{Name: "nome", Handler: func(ctx context.Context, c *Ctx) error {
		return c.Ask(ctx, Reply{Text: "Qual o nome?", Placeholder: "ex.: Nubank", Buttons: [][]Button{{{Text: "x", Data: "x"}}}},
			Input{Action: "nome", TargetID: 42, Payload: "p"})
	}})
	d.HandleReply("nome", func(ctx context.Context, c *Ctx, in Input) error {
		if c.Text == "erro" {
			return Userf("Nome inválido.")
		}
		got = append(got, c.Text+"|"+in.Payload+"|"+strings.Repeat("x", int(in.TargetID/42)))
		return c.Reply(ctx, Reply{Text: "ok " + c.Text})
	})
	return d, c, &now, &got
}

func lastSent(c *fakeClient) sent { out := c.all(); return out[len(out)-1] }

func TestAskAndReply(t *testing.T) {
	store := &memInputs{}
	d, c, _, got := askBot(t, store)

	d.Dispatch(t.Context(), msg(1, "/nome"))
	q := lastSent(c)
	if !q.Reply.ForceReply || q.Reply.Placeholder != "ex.: Nubank" || len(q.Reply.Buttons) != 0 || store.len() != 1 {
		t.Fatalf("pergunta: %+v (abertas=%d)", q, store.len())
	}

	// texto solto e resposta a outra mensagem não são a resposta
	d.Dispatch(t.Context(), msg(2, "Nubank"))
	d.Dispatch(t.Context(), reply(3, "Nubank", q.MessageID+50))
	if len(*got) != 0 || lastSent(c).Reply.Text != MsgFreeText {
		t.Fatalf("texto fora da pergunta foi tratado como resposta: %v", *got)
	}

	// resposta inválida: erro vira uma nova pergunta
	d.Dispatch(t.Context(), reply(4, "erro", q.MessageID))
	q2 := lastSent(c)
	if !q2.Reply.ForceReply || !strings.Contains(q2.Reply.Text, "Nome inválido.") || store.len() != 1 {
		t.Fatalf("reenvio: %+v abertas=%d", q2, store.len())
	}
	d.Dispatch(t.Context(), reply(5, "Nubank", q.MessageID)) // a pergunta antiga já não vale
	if len(*got) != 0 {
		t.Fatal("pergunta substituída ainda aceitou resposta")
	}

	d.Dispatch(t.Context(), reply(6, "Nubank", q2.MessageID))
	if len(*got) != 1 || (*got)[0] != "Nubank|p|x" || lastSent(c).Reply.Text != "ok Nubank" || store.len() != 0 {
		t.Fatalf("resposta: %v abertas=%d", *got, store.len())
	}
	// respondida, fecha
	d.Dispatch(t.Context(), reply(7, "de novo", q2.MessageID))
	if len(*got) != 1 {
		t.Fatal("pergunta respondida aceitou outra resposta")
	}

	// um comando respondendo à pergunta continua sendo comando
	d.Dispatch(t.Context(), msg(8, "/nome"))
	q3 := lastSent(c)
	d.Dispatch(t.Context(), reply(9, "/ajuda", q3.MessageID))
	if store.len() != 1 || lastSent(c).Reply.Text != MsgUnknownCommand {
		t.Errorf("comando na resposta: abertas=%d %+v", store.len(), lastSent(c))
	}
}

func TestAskReplacesAndExpires(t *testing.T) {
	store := &memInputs{}
	d, c, now, got := askBot(t, store)

	d.Dispatch(t.Context(), msg(1, "/nome"))
	q1 := lastSent(c)
	d.Dispatch(t.Context(), msg(2, "/nome"))
	q2 := lastSent(c)
	if store.len() != 1 {
		t.Fatalf("pergunta nova deveria substituir a anterior: %d abertas", store.len())
	}
	d.Dispatch(t.Context(), reply(3, "A", q1.MessageID))
	if len(*got) != 0 {
		t.Fatal("pergunta substituída respondeu")
	}

	*now = now.Add(InputTTL + time.Second)
	d.Dispatch(t.Context(), reply(4, "B", q2.MessageID))
	if len(*got) != 0 || lastSent(c).Reply.Text != MsgInputExpired || store.len() != 0 {
		t.Errorf("vencida: got=%v %+v abertas=%d", *got, lastSent(c), store.len())
	}
}

func TestAskWithoutStoreOrHandler(t *testing.T) {
	d, c, _ := newTestDispatcher()
	d.HandleCommand(Command{Name: "x", Handler: func(ctx context.Context, c *Ctx) error {
		return c.Ask(ctx, Reply{Text: "?"}, Input{Action: "nada"})
	}})
	d.Dispatch(t.Context(), msg(1, "/x"))
	if lastSent(c).Reply.Text != MsgInternalError {
		t.Errorf("sem SetInputs: %+v", lastSent(c))
	}
	d.SetInputs(&memInputs{}, nil)
	d.Dispatch(t.Context(), msg(2, "/x"))
	if lastSent(c).Reply.Text != MsgInternalError {
		t.Errorf("ação sem handler: %+v", lastSent(c))
	}
	// resposta para uma ação que não existe mais segue como texto comum
	s := &memInputs{}
	_ = s.CreatePendingInput(t.Context(), sqlcgen.CreatePendingInputParams{ChatID: 99, MessageID: 5, Action: "antiga", ExpiresAt: time.Now().Add(time.Hour)})
	d.SetInputs(s, nil)
	d.Dispatch(t.Context(), reply(3, "oi", 5))
	if lastSent(c).Reply.Text != MsgFreeText || s.len() != 0 {
		t.Errorf("ação antiga: %+v abertas=%d", lastSent(c), s.len())
	}
}

func TestAskWithRealDB(t *testing.T) {
	s, err := postgres.Open(t.Context(), pgtest.New(t), 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(t.Context(), postgres.MigrateUp, quiet); err != nil {
		t.Fatal(err)
	}
	d, c, now, got := askBot(t, s.Queries)
	d.Dispatch(t.Context(), msg(1, "/nome"))
	q := lastSent(c)
	d.Dispatch(t.Context(), reply(2, "erro", q.MessageID))
	q2 := lastSent(c)
	d.Dispatch(t.Context(), reply(3, "Inter", q2.MessageID))
	if len(*got) != 1 || (*got)[0] != "Inter|p|x" {
		t.Fatalf("banco real: %v", *got)
	}
	d.Dispatch(t.Context(), msg(4, "/nome"))
	*now = now.Add(InputTTL + time.Minute)
	d.Dispatch(t.Context(), reply(5, "X", lastSent(c).MessageID))
	if lastSent(c).Reply.Text != MsgInputExpired {
		t.Errorf("vencida no banco: %+v", lastSent(c))
	}
}
