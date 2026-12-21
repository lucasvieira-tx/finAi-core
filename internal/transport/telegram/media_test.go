package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

func TestParseMedia(t *testing.T) {
	from, chat := &models.User{ID: 7}, models.Chat{ID: 99}
	cases := []struct {
		name string
		m    *models.Message
		want Media
	}{
		{"voz", &models.Message{Voice: &models.Voice{FileID: "v", Duration: 4, FileSize: 9000}},
			Media{Kind: MediaVoice, FileID: "v", MIME: "audio/ogg", Size: 9000, Duration: 4}},
		{"áudio", &models.Message{Audio: &models.Audio{FileID: "a", MimeType: "audio/mpeg", Duration: 30}},
			Media{Kind: MediaAudio, FileID: "a", MIME: "audio/mpeg", Duration: 30}},
		{"foto", &models.Message{Caption: "  no inter ", Photo: []models.PhotoSize{
			{FileID: "p90", Width: 90, Height: 160}, {FileID: "p1280", Width: 720, Height: 1280, FileSize: 200000}, {FileID: "p2560", Width: 1440, Height: 2560},
		}}, Media{Kind: MediaPhoto, FileID: "p1280", MIME: "image/jpeg", Size: 200000, Width: 720, Height: 1280}},
		{"foto enorme", &models.Message{Photo: []models.PhotoSize{{FileID: "g", Width: 4000, Height: 3000}, {FileID: "h", Width: 2000, Height: 1800}}},
			Media{Kind: MediaPhoto, FileID: "h", MIME: "image/jpeg", Width: 2000, Height: 1800}},
		{"imagem como arquivo", &models.Message{Document: &models.Document{FileID: "d", MimeType: "image/PNG"}},
			Media{Kind: MediaImage, FileID: "d", MIME: "image/png"}},
		{"pdf", &models.Message{Document: &models.Document{FileID: "f", MimeType: "application/pdf"}},
			Media{Kind: MediaFile, FileID: "f", MIME: "application/pdf"}},
	}
	for _, tc := range cases {
		tc.m.From, tc.m.Chat, tc.m.ID = from, chat, 5
		req, ok := parseUpdate(&models.Update{ID: 1, Message: tc.m})
		if !ok || req.Media == nil || *req.Media != tc.want {
			t.Errorf("%s: %+v ok=%v, quer %+v", tc.name, req.Media, ok, tc.want)
			continue
		}
		if req.Command != "" {
			t.Errorf("%s: legenda virou comando", tc.name)
		}
	}
	req, _ := parseUpdate(&models.Update{ID: 2, Message: &models.Message{From: from, Chat: chat, Caption: " /gasto no inter ", Photo: []models.PhotoSize{{FileID: "p", Width: 10, Height: 10}}}})
	if req.Caption != "/gasto no inter" || req.Text != req.Caption || req.Command != "" {
		t.Errorf("legenda: %+v", req)
	}
}

func TestMediaRouting(t *testing.T) {
	d, c, _ := newTestDispatcher()
	var got *Media
	d.HandleMedia(MediaVoice, func(ctx context.Context, cx *Ctx) error {
		got = cx.Media
		data, err := cx.Download(ctx, 10)
		if err != nil {
			return err
		}
		return cx.Reply(ctx, Reply{Text: "ouvi " + string(data)})
	})
	c.addFile("v1", []byte("oi"))
	voice := func(id int64, file string, size int64) Request {
		return Request{UpdateID: id, UserID: owner, ChatID: 99, MessageID: 3, Media: &Media{Kind: MediaVoice, FileID: file, Size: size}}
	}
	d.Dispatch(t.Context(), voice(1, "v1", 2))
	out := c.all()
	if got == nil || len(out) != 1 || out[0].Reply.Text != "ouvi oi" || len(c.actions) != 1 || c.actions[0] != "typing" {
		t.Fatalf("voz: %+v %+v %v", got, out, c.actions)
	}
	// tamanho informado acima do limite: nem baixa
	d.Dispatch(t.Context(), voice(2, "v1", 11))
	if out := c.all(); !strings.Contains(out[len(out)-1].Reply.Text, "Algo deu errado") {
		t.Fatalf("grande demais: %+v", out[len(out)-1])
	}

	// tipos sem handler
	for i, m := range []Media{{Kind: MediaPhoto}, {Kind: MediaAudio}, {Kind: MediaFile, MIME: "application/pdf"}, {Kind: MediaFile, MIME: "text/csv"}} {
		d.Dispatch(t.Context(), Request{UpdateID: int64(10 + i), UserID: owner, ChatID: 99, Media: &m})
	}
	out = c.all()[2:]
	for i, want := range []string{"Ainda não leio fotos", "Ainda não entendo áudio", "Ainda não leio PDF", "Não sei ler esse tipo"} {
		if !strings.Contains(out[i].Reply.Text, want) {
			t.Errorf("sem handler %d: %q", i, out[i].Reply.Text)
		}
	}
}

func TestMediaIsNotAnAnswer(t *testing.T) {
	b := newLedgerBot(t)
	q := asked(t, b.click(t, button(t, one(t, b.send(t, "/categorias")).Reply, "Nova")))
	req := Request{UpdateID: 500, UserID: owner, ChatID: 99, MessageID: 600, ReplyToMessageID: q.MessageID, Media: &Media{Kind: MediaFile, MIME: "application/pdf"}}
	before := len(b.client.all())
	b.d.Dispatch(t.Context(), req)
	out := b.client.all()[before:]
	if len(out) != 1 || !strings.Contains(out[0].Reply.Text, "PDF") {
		t.Fatalf("arquivo como resposta: %+v", out)
	}
}

// TestBotClientDownload usa o cliente real contra um servidor falso da Bot API.
func TestBotClientDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bot" + testToken + "/getMe":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"id": 1, "is_bot": true, "first_name": "x"}})
		case "/bot" + testToken + "/getFile":
			_ = r.ParseMultipartForm(1 << 20)
			id := r.FormValue("file_id")
			res := map[string]any{"file_id": id, "file_path": "voice/" + id + ".oga", "file_size": 5}
			if id == "big" {
				res["file_size"] = 1 << 30
			}
			if id == "nope" {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": 400, "description": "Bad Request: file not found " + testToken})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": res})
		case "/file/bot" + testToken + "/voice/ok.oga":
			_, _ = w.Write([]byte("hello"))
		case "/file/bot" + testToken + "/voice/liar.oga":
			_, _ = w.Write([]byte(strings.Repeat("x", 100))) // maior que o informado
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	b, err := bot.New(testToken, bot.WithServerURL(srv.URL), bot.WithSkipGetMe())
	if err != nil {
		t.Fatal(err)
	}
	c := botClient{b: b, http: &http.Client{Timeout: 5 * time.Second}}
	ctx := t.Context()

	if data, err := c.Download(ctx, "ok", 10); err != nil || string(data) != "hello" {
		t.Fatalf("ok: %q %v", data, err)
	}
	if _, err := c.Download(ctx, "big", 10); !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("big: %v", err)
	}
	if _, err := c.Download(ctx, "liar", 10); !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("liar: %v", err)
	}
	for _, id := range []string{"nope", "missing"} {
		_, err := c.Download(ctx, id, 10)
		if !errors.Is(err, ErrDownload) || strings.Contains(err.Error(), testToken) {
			t.Errorf("%s: %v", id, err)
		}
	}
}

// TestBotClientSendPhoto: por file_id (campo de texto) e pelos bytes (upload), devolvendo o
// file_id da maior versão; erro sem o texto da biblioteca.
func TestBotClientSendPhoto(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bot"+testToken+"/sendPhoto" {
			http.NotFound(w, r)
			return
		}
		_ = r.ParseMultipartForm(1 << 20)
		if f, h, err := r.FormFile("photo"); err == nil {
			data, _ := io.ReadAll(f)
			got = append(got, "upload:"+h.Filename+":"+string(data))
		} else {
			got = append(got, "id:"+r.FormValue("photo"))
		}
		if r.FormValue("photo") == "ruim" {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": 400, "description": "Bad Request " + testToken})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{
			"message_id": 1, "date": 0, "chat": map[string]any{"id": 99, "type": "private"},
			"photo": []map[string]any{{"file_id": "pequena", "file_unique_id": "a", "width": 90, "height": 90},
				{"file_id": "grande", "file_unique_id": "b", "width": 1280, "height": 1280}},
		}})
	}))
	t.Cleanup(srv.Close)
	b, err := bot.New(testToken, bot.WithServerURL(srv.URL), bot.WithSkipGetMe())
	if err != nil {
		t.Fatal(err)
	}
	c := botClient{b: b}
	if id, err := c.SendPhoto(t.Context(), 99, Photo{FileID: "abc"}); err != nil || id != "grande" {
		t.Errorf("por file_id: %q %v", id, err)
	}
	if id, err := c.SendPhoto(t.Context(), 99, Photo{Data: []byte("png!"), MIME: "image/png"}); err != nil || id != "grande" {
		t.Errorf("upload: %q %v", id, err)
	}
	if _, err := c.SendPhoto(t.Context(), 99, Photo{FileID: "ruim"}); !errors.Is(err, ErrSendPhoto) || strings.Contains(err.Error(), testToken) {
		t.Errorf("erro: %v", err)
	}
	if strings.Join(got, ",") != "id:abc,upload:comprovante.png:png!,id:ruim" {
		t.Errorf("requisições: %v", got)
	}
}
