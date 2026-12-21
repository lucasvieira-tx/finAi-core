package app

import (
	"context"
	"errors"
	"strings"
)

// MaxAudioSeconds é a duração máxima de um áudio (ADR 0011 §5).
const MaxAudioSeconds = 120

// Erros do áudio.
var (
	ErrAudioOff     = errors.New("transcrição de áudio não configurada")
	ErrAudioTooLong = errors.New("áudio longo demais")
	ErrAudioFormat  = errors.New("formato de áudio não aceito")
	ErrAudioEmpty   = errors.New("não deu para entender o áudio")
)

// Transcriber transforma áudio em texto (implementado por *ai.Client).
type Transcriber interface {
	CanTranscribe() bool
	Transcribe(ctx context.Context, audio []byte, filename, mime string, durationSec int) (string, error)
}

// SetTranscriber liga o áudio. Sem ele (ou com ele desligado), InterpretAudio devolve ErrAudioOff.
func (f *FreeText) SetTranscriber(t Transcriber) { f.tr = t }

// CanTranscribe indica se o áudio está ligado.
func (f *FreeText) CanTranscribe() bool { return f.tr != nil && f.tr.CanTranscribe() }

// audioFiles: extensão que a API de transcrição usa para reconhecer o formato.
var audioFiles = map[string]string{
	"audio/ogg": "voz.ogg", "audio/opus": "voz.ogg", "audio/mpeg": "audio.mp3", "audio/mp3": "audio.mp3",
	"audio/mp4": "audio.m4a", "audio/m4a": "audio.m4a", "audio/x-m4a": "audio.m4a", "audio/aac": "audio.m4a",
	"audio/wav": "audio.wav", "audio/x-wav": "audio.wav", "audio/webm": "audio.webm", "audio/flac": "audio.flac",
}

// AudioFilename devolve o nome de arquivo para o MIME, ou "" se o formato não for aceito.
func AudioFilename(mime string) string {
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(mime)), ";")
	return audioFiles[base]
}

// InterpretAudio transcreve o áudio e segue o caminho do texto livre (ADR 0011 §1), com
// source = audio. Devolve também a transcrição, mesmo quando a extração falha (para o bot
// mostrar o que entendeu). O áudio não é guardado. Uma pergunta devolve ErrNotATransaction.
func (f *FreeText) InterpretAudio(ctx context.Context, audio []byte, mime string, seconds int) (TxView, string, error) {
	o, text, err := f.UnderstandAudio(ctx, audio, mime, seconds)
	if err == nil && o.Question != nil {
		err = ErrNotATransaction
	}
	return o.Tx, text, err
}

// UnderstandAudio é o InterpretAudio que também aceita perguntas (ADR 0013 §4).
func (f *FreeText) UnderstandAudio(ctx context.Context, audio []byte, mime string, seconds int) (Outcome, string, error) {
	if !f.CanTranscribe() {
		return Outcome{}, "", ErrAudioOff
	}
	if seconds > MaxAudioSeconds {
		return Outcome{}, "", ErrAudioTooLong
	}
	name := AudioFilename(mime)
	if name == "" {
		return Outcome{}, "", ErrAudioFormat
	}
	text, err := f.tr.Transcribe(ctx, audio, name, mime, seconds)
	if err != nil {
		return Outcome{}, "", err
	}
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return Outcome{}, "", ErrAudioEmpty
	}
	o, err := f.interpret(ctx, text, SourceAudio)
	return o, text, err
}
