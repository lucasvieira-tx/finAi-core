package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

type fakeTranscriber struct {
	on    bool
	text  string
	err   error
	calls int
	name  string
	sec   int
}

func (f *fakeTranscriber) CanTranscribe() bool { return f.on }

func (f *fakeTranscriber) Transcribe(_ context.Context, _ []byte, name, _ string, sec int) (string, error) {
	f.calls++
	f.name, f.sec = name, sec
	return f.text, f.err
}

func TestInterpretAudio(t *testing.T) {
	ft, _, f, _ := newFreeText(t)
	ctx := t.Context()
	if _, _, err := ft.InterpretAudio(ctx, []byte("x"), "audio/ogg", 3); !errors.Is(err, app.ErrAudioOff) {
		t.Fatalf("sem transcritor: %v", err)
	}
	tr := &fakeTranscriber{on: true, text: "  gastei  45 no   mercado "}
	ft.SetTranscriber(tr)
	f.out = extraction("expense", "45", "", "mercado", "")

	v, text, err := ft.InterpretAudio(ctx, []byte("x"), "audio/ogg; codecs=opus", 4)
	if err != nil {
		t.Fatal(err)
	}
	if text != "gastei 45 no mercado" || f.last.User != text || tr.name != "voz.ogg" || tr.sec != 4 {
		t.Errorf("transcrição: %q / %q / %q", text, f.last.User, tr.name)
	}
	if !v.Pending() || v.AmountCents != 4500 || v.Source != app.SourceAudio {
		t.Errorf("lançamento: %+v", v)
	}

	// extração falha: a transcrição volta mesmo assim
	f.out = map[string]any{"is_transaction": false, "kind": "expense", "amount": "", "date": "", "description": "", "category_tag": ""}
	if _, text, err := ft.InterpretAudio(ctx, []byte("x"), "audio/ogg", 2); !errors.Is(err, app.ErrNotATransaction) || text == "" {
		t.Errorf("não é lançamento: %q %v", text, err)
	}

	calls := tr.calls
	if _, _, err := ft.InterpretAudio(ctx, []byte("x"), "audio/ogg", app.MaxAudioSeconds+1); !errors.Is(err, app.ErrAudioTooLong) {
		t.Errorf("longo: %v", err)
	}
	if _, _, err := ft.InterpretAudio(ctx, []byte("x"), "video/mp4", 2); !errors.Is(err, app.ErrAudioFormat) {
		t.Errorf("formato: %v", err)
	}
	if tr.calls != calls {
		t.Error("chamou a IA para áudio recusado")
	}
	tr.text = "   "
	if _, _, err := ft.InterpretAudio(ctx, []byte("x"), "audio/mpeg", 2); !errors.Is(err, app.ErrAudioEmpty) {
		t.Errorf("vazio: %v", err)
	}
	tr.err = ai.ErrBudgetExceeded
	if _, _, err := ft.InterpretAudio(ctx, []byte("x"), "audio/ogg", 2); !errors.Is(err, ai.ErrBudgetExceeded) {
		t.Errorf("teto: %v", err)
	}
	tr.on = false
	if ft.CanTranscribe() {
		t.Error("desligado")
	}
}

func TestAudioFilename(t *testing.T) {
	for mime, want := range map[string]string{"audio/ogg": "voz.ogg", "Audio/MPEG": "audio.mp3", "audio/x-m4a": "audio.m4a", "audio/wav; x=1": "audio.wav", "application/pdf": "", "": ""} {
		if got := app.AudioFilename(mime); got != want {
			t.Errorf("%q: %q", mime, got)
		}
	}
}
