package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type sent struct {
	Kind      string // send | edit | answer | photo | document
	ChatID    int64
	MessageID int
	Reply     Reply
	Callback  string
	Text      string   // texto do answer
	Photo     Photo    // só em photo
	Doc       Document // só em document
}

type fakeClient struct {
	mu      sync.Mutex
	out     []sent
	err     error
	files   map[string][]byte // file_id → bytes para o Download
	actions []string          // ChatAction recebidas (não entram em out)
	badIDs  map[string]bool   // file_ids que o SendPhoto recusa
}

func (f *fakeClient) SendPhoto(_ context.Context, chatID int64, p Photo) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p.FileID != "" && f.badIDs[p.FileID] {
		return "", ErrSendPhoto
	}
	f.out = append(f.out, sent{Kind: "photo", ChatID: chatID, Photo: p})
	return fmt.Sprintf("sent-%d", len(f.out)), f.err
}

func (f *fakeClient) SendDocument(_ context.Context, chatID int64, doc Document) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.out = append(f.out, sent{Kind: "document", ChatID: chatID, Doc: doc})
	return f.err
}

func (f *fakeClient) ChatAction(_ context.Context, _ int64, action string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, action)
	return nil
}

func (f *fakeClient) Download(_ context.Context, fileID string, maxBytes int64) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.files[fileID]
	if !ok {
		return nil, ErrDownload
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrFileTooLarge
	}
	return data, nil
}

func (f *fakeClient) addFile(id string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.files == nil {
		f.files = map[string][]byte{}
	}
	f.files[id] = data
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
