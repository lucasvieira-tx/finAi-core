package telegram

import (
	"testing"

	"github.com/go-telegram/bot/models"
)

func TestSplitCommand(t *testing.T) {
	cases := []struct{ in, cmd, args string }{
		{"/start", "start", ""},
		{"/Gasto 45,90 ifood", "gasto", "45,90 ifood"},
		{"/gasto@finai_bot   45  ifood  ", "gasto", "45  ifood"},
		{"  /ajuda  ", "ajuda", ""},
		{"gastei 45 no ifood", "", "gastei 45 no ifood"},
	}
	for _, c := range cases {
		cmd, args := splitCommand(c.in)
		if cmd != c.cmd || args != c.args {
			t.Errorf("splitCommand(%q) = (%q, %q), quer (%q, %q)", c.in, cmd, args, c.cmd, c.args)
		}
	}
}

func TestParseUpdate(t *testing.T) {
	msg := &models.Update{ID: 1, Message: &models.Message{
		ID: 10, Text: "/saldo", From: &models.User{ID: 7}, Chat: models.Chat{ID: 99, Type: models.ChatTypePrivate},
	}}
	req, ok := parseUpdate(msg)
	if !ok || req.UserID != 7 || req.ChatID != 99 || req.MessageID != 10 || req.Command != "saldo" || req.IsCallback() || req.Group {
		t.Errorf("mensagem: %+v ok=%v", req, ok)
	}

	cb := &models.Update{ID: 2, CallbackQuery: &models.CallbackQuery{
		ID: "cb1", Data: "extrato:2", From: models.User{ID: 7},
		Message: models.MaybeInaccessibleMessage{Message: &models.Message{ID: 11, Chat: models.Chat{ID: 99, Type: models.ChatTypePrivate}}},
	}}
	req, ok = parseUpdate(cb)
	if !ok || !req.IsCallback() || req.CallbackData != "extrato:2" || req.ChatID != 99 || req.MessageID != 11 {
		t.Errorf("callback: %+v ok=%v", req, ok)
	}

	group := &models.Update{ID: 6, Message: &models.Message{
		ID: 12, Text: "/saldo", From: &models.User{ID: 7}, Chat: models.Chat{ID: -100, Type: models.ChatTypeSupergroup},
	}}
	if req, ok := parseUpdate(group); !ok || !req.Group {
		t.Errorf("grupo: %+v ok=%v", req, ok)
	}

	ignored := []*models.Update{
		{ID: 3, EditedMessage: &models.Message{Text: "x"}},
		{ID: 4, Message: &models.Message{From: &models.User{ID: 7}}}, // sem texto (ex.: figurinha)
		{ID: 5, Message: &models.Message{Text: "oi"}},                // sem remetente (canal)
	}
	for _, u := range ignored {
		if _, ok := parseUpdate(u); ok {
			t.Errorf("update %d deveria ser ignorado", u.ID)
		}
	}
}

func TestParseReply(t *testing.T) {
	u := &models.Update{ID: 9, Message: &models.Message{
		ID: 20, From: &models.User{ID: 7}, Chat: models.Chat{ID: 99}, Text: "23,50",
		ReplyToMessage: &models.Message{ID: 15},
	}}
	req, ok := parseUpdate(u)
	if !ok || req.ReplyToMessageID != 15 || req.Text != "23,50" {
		t.Errorf("resposta: %+v ok=%v", req, ok)
	}
}
