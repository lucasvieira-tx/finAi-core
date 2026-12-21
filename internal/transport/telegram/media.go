package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// MediaKind é o tipo de arquivo recebido.
type MediaKind string

const (
	MediaVoice MediaKind = "voice" // mensagem de voz (OGG/Opus)
	MediaAudio MediaKind = "audio" // arquivo de áudio
	MediaPhoto MediaKind = "photo" // foto (o Telegram recomprime em JPEG)
	MediaImage MediaKind = "image" // imagem enviada como arquivo (JPEG, PNG ou WebP)
	MediaFile  MediaKind = "file"  // outro arquivo (PDF, planilha…): não tratado
)

// MaxPhotoSide é o maior lado da versão da foto usada (ADR 0011 §2).
const MaxPhotoSide = 1600

// Media é o arquivo de uma mensagem. Os bytes só vêm com Ctx.Download.
type Media struct {
	Kind         MediaKind
	FileID       string
	FileUniqueID string
	MIME         string
	Size         int64 // bytes, como o Telegram informa (0 se desconhecido)
	Duration     int   // segundos (voz e áudio)
	Width        int
	Height       int
}

// Erros do download.
var (
	ErrFileTooLarge = errors.New("telegram: arquivo grande demais")
	ErrDownload     = errors.New("telegram: falha ao baixar o arquivo")
)

// imageMIMEs são as imagens aceitas como arquivo.
var imageMIMEs = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

// parseMedia lê o arquivo da mensagem; nil se não houver.
func parseMedia(m *models.Message) *Media {
	switch {
	case m.Voice != nil:
		v := m.Voice
		return &Media{Kind: MediaVoice, FileID: v.FileID, FileUniqueID: v.FileUniqueID, MIME: orDefault(v.MimeType, "audio/ogg"), Size: v.FileSize, Duration: v.Duration}
	case m.Audio != nil:
		a := m.Audio
		return &Media{Kind: MediaAudio, FileID: a.FileID, FileUniqueID: a.FileUniqueID, MIME: a.MimeType, Size: a.FileSize, Duration: a.Duration}
	case len(m.Photo) > 0:
		p := pickPhoto(m.Photo)
		return &Media{Kind: MediaPhoto, FileID: p.FileID, FileUniqueID: p.FileUniqueID, MIME: "image/jpeg", Size: int64(p.FileSize), Width: p.Width, Height: p.Height}
	case m.Document != nil:
		d := m.Document
		kind := MediaFile
		if imageMIMEs[strings.ToLower(d.MimeType)] {
			kind = MediaImage
		}
		return &Media{Kind: kind, FileID: d.FileID, FileUniqueID: d.FileUniqueID, MIME: strings.ToLower(d.MimeType), Size: d.FileSize}
	}
	return nil
}

// pickPhoto escolhe a maior versão com o maior lado até MaxPhotoSide; se nenhuma couber, a menor.
func pickPhoto(sizes []models.PhotoSize) models.PhotoSize {
	best, smallest := -1, 0
	for i, p := range sizes {
		side := max(p.Width, p.Height)
		if side <= MaxPhotoSide && (best < 0 || side > max(sizes[best].Width, sizes[best].Height)) {
			best = i
		}
		if side < max(sizes[smallest].Width, sizes[smallest].Height) {
			smallest = i
		}
	}
	if best < 0 {
		return sizes[smallest]
	}
	return sizes[best]
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// HandleMedia define o handler de um tipo de arquivo. Antes dele, o bot mostra "digitando…".
func (d *Dispatcher) HandleMedia(kind MediaKind, h HandlerFunc) {
	if _, dup := d.media[kind]; dup {
		panic("telegram: mídia duplicada: " + string(kind))
	}
	d.media[kind] = h
}

func (d *Dispatcher) mediaRoute(req *Request) (string, HandlerFunc) {
	route := "midia:" + string(req.Media.Kind)
	h, ok := d.media[req.Media.Kind]
	if !ok {
		return route, func(ctx context.Context, c *Ctx) error { return c.Reply(ctx, Reply{Text: unsupportedMedia(c.Media)}) }
	}
	return route, func(ctx context.Context, c *Ctx) error {
		// "digitando…" é só um aviso visual: uma falha aqui não impede o handler
		_ = c.client.ChatAction(ctx, c.ChatID, "typing")
		return h(ctx, c)
	}
}

func unsupportedMedia(m *Media) string {
	switch m.Kind {
	case MediaVoice, MediaAudio:
		return "🎙️ Ainda não entendo áudio. Escreva o lançamento, ex.: <i>gastei 45 no mercado</i>."
	case MediaPhoto, MediaImage:
		return "📷 Ainda não leio fotos. Escreva o lançamento, ex.: <i>gastei 45 no mercado</i>."
	case MediaFile:
		if m.MIME == "application/pdf" {
			return "📄 Ainda não leio PDF. Mande um print do comprovante ou escreva o lançamento."
		}
	}
	return "Não sei ler esse tipo de arquivo. Mande texto, uma mensagem de voz ou a foto do comprovante."
}

// Download baixa o arquivo da mensagem, até maxBytes. ErrFileTooLarge se passar do limite.
func (c *Ctx) Download(ctx context.Context, maxBytes int64) ([]byte, error) {
	if c.Media == nil {
		return nil, errors.New("telegram: a mensagem não tem arquivo")
	}
	if c.Media.Size > maxBytes {
		return nil, ErrFileTooLarge
	}
	return c.client.Download(ctx, c.Media.FileID, maxBytes)
}

// ---- cliente real ----

func (c botClient) ChatAction(ctx context.Context, chatID int64, action string) error {
	_, err := c.b.SendChatAction(ctx, &bot.SendChatActionParams{ChatID: chatID, Action: models.ChatAction(action)})
	return err
}

// Download usa getFile + o link de download. O link contém o token do bot: nenhum erro daqui
// carrega a URL nem o texto original da biblioteca (que pode conter a URL).
func (c botClient) Download(ctx context.Context, fileID string, maxBytes int64) ([]byte, error) {
	f, err := c.b.GetFile(ctx, &bot.GetFileParams{FileID: fileID})
	if err != nil {
		return nil, downloadError(ctx, "getFile")
	}
	if f.FileSize > maxBytes {
		return nil, ErrFileTooLarge
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.b.FileDownloadLink(f), nil)
	if err != nil {
		return nil, downloadError(ctx, "request")
	}
	hc := c.http
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, downloadError(ctx, "http")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w (status %d)", ErrDownload, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, downloadError(ctx, "read")
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrFileTooLarge
	}
	return data, nil
}

func downloadError(ctx context.Context, step string) error {
	if ctx.Err() != nil {
		return fmt.Errorf("%w (%s): %w", ErrDownload, step, ctx.Err())
	}
	return fmt.Errorf("%w (%s)", ErrDownload, step)
}
