package telegram

import (
	"context"
	"strings"
	"testing"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
)

type fakeTranscriber struct {
	off   bool
	text  string
	err   error
	calls int
}

func (f *fakeTranscriber) CanTranscribe() bool { return !f.off }

func (f *fakeTranscriber) Transcribe(context.Context, []byte, string, string, int) (string, error) {
	f.calls++
	return f.text, f.err
}

// voice manda uma mensagem de voz com o arquivo fileID.
func (b *ledgerBot) voice(t *testing.T, fileID string, seconds int) []sent {
	t.Helper()
	b.nextID++
	before := len(b.client.all())
	b.d.Dispatch(t.Context(), Request{UpdateID: b.nextID, UserID: owner, ChatID: 99, MessageID: int(b.nextID),
		Media: &Media{Kind: MediaVoice, FileID: fileID, MIME: "audio/ogg", Size: 1000, Duration: seconds}})
	return b.client.all()[before:]
}

func TestVoiceCreatesPending(t *testing.T) {
	b := newLedgerBot(t)
	b.client.addFile("v1", []byte("OggS"))
	b.tr.text = "gastei 45 no <mercado>"
	b.aiSays("expense", "45", "mercado", "")

	r := one(t, b.voice(t, "v1", 4))
	mustContain(t, r.Reply.Text, "🎙️ <i>“gastei 45 no &lt;mercado&gt;”</i>", "Confirma este lançamento?", "R$ 45,00", "mercado")
	ok := edited(t, b.click(t, button(t, r.Reply, "Confirmar")))
	mustContain(t, ok.Reply.Text, "Despesa registrada")
	mustContain(t, one(t, b.send(t, "/extrato")).Reply.Text, "R$ 45,00")
	if b.ai.last.User != "gastei 45 no <mercado>" {
		t.Errorf("texto enviado à extração: %q", b.ai.last.User)
	}
}

func TestVoiceErrors(t *testing.T) {
	b := newLedgerBot(t)
	b.client.addFile("v1", []byte("OggS"))

	mustContain(t, one(t, b.voice(t, "v1", 121)).Reply.Text, "Áudio longo demais: mande até 2 minutos")
	if b.tr.calls != 0 {
		t.Error("transcreveu áudio longo")
	}

	// transcreveu, mas não é lançamento: mostra o que ouviu
	b.tr.text = "bom dia"
	b.ai.out = map[string]any{"is_transaction": false, "kind": "expense", "amount": "", "date": "", "description": "", "category_tag": "", "account": "", "installments": 0, "amount_per_installment": false}
	mustContain(t, one(t, b.voice(t, "v1", 2)).Reply.Text, "🎙️ <i>“bom dia”</i>", "Não entendi isso como um gasto")

	b.tr.text = " "
	mustContain(t, one(t, b.voice(t, "v1", 2)).Reply.Text, "Não consegui entender o áudio")

	b.tr.err = ai.ErrBudgetExceeded
	mustContain(t, one(t, b.voice(t, "v1", 2)).Reply.Text, "teto mensal da IA")

	b.tr.err, b.tr.off = nil, true
	mustContain(t, one(t, b.voice(t, "v1", 2)).Reply.Text, "O áudio não está ligado", "OPENAI_TRANSCRIBE_MODEL")

	// arquivo que não baixa: erro genérico, sem detalhes
	b.tr.off = false
	out := one(t, b.voice(t, "sumiu", 2))
	if !strings.Contains(out.Reply.Text, "Algo deu errado") {
		t.Errorf("download falhou: %q", out.Reply.Text)
	}
}
