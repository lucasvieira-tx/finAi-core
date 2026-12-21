package telegram

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/lucasvieira-tx/finAi-core/internal/app"
)

// anxPrefix é o botão 📎 Comprovante: "anx:<id do lançamento>" (ADR 0012).
const anxPrefix = "anx"

func attachmentButton(id int64) Button {
	return Button{Text: "📎 Comprovante", Data: anxPrefix + ":" + strconv.FormatInt(id, 10)}
}

// attachment reenvia a foto do comprovante: pelo file_id e, se o Telegram não o aceitar
// mais, pelos bytes guardados (e guarda o file_id novo).
func (h *ledgerHandlers) attachment(ctx context.Context, c *Ctx) error {
	id, err := strconv.ParseInt(strings.TrimPrefix(c.CallbackData, anxPrefix+":"), 10, 64)
	if err != nil {
		return Userf(MsgStaleButton)
	}
	a, err := h.l.Attachment(ctx, id)
	if errors.Is(err, app.ErrNoAttachment) {
		return Userf("📎 Esse lançamento não tem comprovante (ou foi excluído).")
	}
	if err != nil {
		return err
	}
	caption := "📎 Comprovante do lançamento"
	if a.FileID != "" {
		if _, err := c.SendPhoto(ctx, Photo{FileID: a.FileID, Caption: caption}); err == nil {
			return nil
		}
	}
	if len(a.Data) == 0 {
		return Userf("📎 Não consegui reenviar o comprovante.")
	}
	fileID, err := c.SendPhoto(ctx, Photo{Data: a.Data, MIME: a.MIME, Caption: caption})
	if err != nil {
		return Userf("📎 Não consegui reenviar o comprovante. Tente de novo em instantes.")
	}
	if fileID != "" {
		return h.l.SetAttachmentFileID(ctx, a.ID, fileID)
	}
	return nil
}
