package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const testToken = "123:TESTTOKEN"

// fakeTelegram imita os métodos da Bot API usados pelo bot.
type fakeTelegram struct {
	mu        sync.Mutex
	pending   []map[string]any // updates a entregar no próximo getUpdates
	calls     []string
	sentTexts []string
	sentChats []string
	gotSent   chan struct{}
}

func newFakeTelegram(t *testing.T, updates ...map[string]any) (*fakeTelegram, *httptest.Server) {
	f := &fakeTelegram{pending: updates, gotSent: make(chan struct{}, 10)}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeTelegram) serve(w http.ResponseWriter, r *http.Request) {
	prefix := "/bot" + testToken + "/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.Error(w, `{"ok":false,"error_code":401,"description":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	method := strings.TrimPrefix(r.URL.Path, prefix)
	_ = r.ParseMultipartForm(1 << 20)

	f.mu.Lock()
	f.calls = append(f.calls, method)
	var result any = true
	switch method {
	case "getMe":
		result = map[string]any{"id": 1, "is_bot": true, "first_name": "finAi", "username": "finai_test_bot"}
	case "getUpdates":
		result = f.pending
		f.pending = []map[string]any{}
		if len(result.([]map[string]any)) == 0 {
			f.mu.Unlock()
			select { // simula a espera do long polling sem girar em falso
			case <-r.Context().Done():
			case <-time.After(50 * time.Millisecond):
			}
			f.mu.Lock()
		}
	case "sendMessage":
		f.sentTexts = append(f.sentTexts, r.FormValue("text"))
		f.sentChats = append(f.sentChats, r.FormValue("chat_id"))
		result = map[string]any{"message_id": 100, "date": 0, "chat": map[string]any{"id": 99, "type": "private"}}
		f.gotSent <- struct{}{}
	}
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
}

func (f *fakeTelegram) snapshot() (calls, texts, chats []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...), append([]string(nil), f.sentTexts...), append([]string(nil), f.sentChats...)
}

func update(id int64, userID int64, text string) map[string]any {
	return map[string]any{
		"update_id": id,
		"message": map[string]any{
			"message_id": id, "date": 0, "text": text,
			"from":     map[string]any{"id": userID, "is_bot": false, "first_name": "Teste"},
			"chat":     map[string]any{"id": 99, "type": "private"},
			"entities": []map[string]any{{"type": "bot_command", "offset": 0, "length": len(strings.Fields(text)[0])}},
		},
	}
}

func TestBotEndToEndWithFakeTelegram(t *testing.T) {
	fake, srv := newFakeTelegram(t,
		update(1, 666, "/start"),   // estranho: ignorado
		update(2, owner, "/start"), // dono: respondido
		update(2, owner, "/start"), // reentrega: ignorada
	)

	d := NewDispatcher(owner, &fakeMarker{}, quiet)
	RegisterBasic(d, "0.3.0")

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b, err := NewBot(ctx, Options{Token: testToken, ServerURL: srv.URL, PollTimeout: 2 * time.Second}, d, quiet)
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- b.Run(ctx) }()

	select {
	case <-fake.gotSent:
	case <-time.After(5 * time.Second):
		t.Fatal("o bot não respondeu ao /start")
	}
	time.Sleep(200 * time.Millisecond) // dá tempo de uma eventual resposta indevida aparecer
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run não encerrou após cancelar o contexto")
	}

	calls, texts, chats := fake.snapshot()
	if len(texts) != 1 || !strings.Contains(texts[0], "finAi") || chats[0] != "99" {
		t.Errorf("esperava exatamente 1 resposta ao dono no chat 99; veio texts=%q chats=%q", texts, chats)
	}
	joined := strings.Join(calls, ",")
	for _, m := range []string{"getMe", "deleteWebhook", "setMyCommands", "getUpdates", "sendMessage"} {
		if !strings.Contains(joined, m) {
			t.Errorf("método %s não foi chamado (chamadas: %s)", m, joined)
		}
	}
}

func TestNewBotInvalidTokenDoesNotLeakToken(t *testing.T) {
	_, srv := newFakeTelegram(t)
	d := NewDispatcher(owner, &fakeMarker{}, quiet)
	_, err := NewBot(t.Context(), Options{Token: "999:SEGREDO", ServerURL: srv.URL}, d, quiet)
	if err == nil {
		t.Fatal("token inválido deveria falhar")
	}
	if strings.Contains(err.Error(), "SEGREDO") {
		t.Errorf("erro vazou o token: %v", err)
	}
}
