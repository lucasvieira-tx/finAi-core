package telegram

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type sent struct {
	Kind      string // send | edit | answer
	ChatID    int64
	MessageID int
	Reply     Reply
	Callback  string
	Text      string // texto do answer
}

type fakeClient struct {
	mu  sync.Mutex
	out []sent
	err error
}

func (f *fakeClient) Send(_ context.Context, chatID int64, r Reply) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.out = append(f.out, sent{Kind: "send", ChatID: chatID, Reply: r, MessageID: 1000 + len(f.out)})
	return 1000 + len(f.out) - 1, f.err
}

func (f *fakeClient) Edit(_ context.Context, chatID int64, messageID int, r Reply) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.out = append(f.out, sent{Kind: "edit", ChatID: chatID, MessageID: messageID, Reply: r})
	return f.err
}

func (f *fakeClient) AnswerCallback(_ context.Context, id, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.out = append(f.out, sent{Kind: "answer", Callback: id, Text: text})
	return f.err
}

func (f *fakeClient) all() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sent(nil), f.out...)
}

type fakeMarker struct {
	mu   sync.Mutex
	seen map[int64]bool
	err  error
}

func (m *fakeMarker) MarkUpdateProcessed(_ context.Context, id int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return 0, m.err
	}
	if m.seen == nil {
		m.seen = map[int64]bool{}
	}
	if m.seen[id] {
		return 0, nil
	}
	m.seen[id] = true
	return 1, nil
}

var errBoom = errors.New("boom")
