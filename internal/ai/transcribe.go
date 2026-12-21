package ai

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/openai/openai-go/v3"

	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// PurposeTranscribe é a finalidade gravada em ai_calls para a transcrição.
const PurposeTranscribe = "transcribe"

// CanTranscribe indica se a transcrição está ligada (IA ligada e modelo configurado).
func (c *Client) CanTranscribe() bool { return c.cfg.Enabled && c.cfg.TranscribeModel != "" }

// TranscribeCost: segundos × preço por minuto, arredondado para cima em micro-dólares.
func TranscribeCost(seconds int, pricePerMinMicro int64) int64 {
	if seconds <= 0 || pricePerMinMicro <= 0 {
		return 0
	}
	return (int64(seconds)*pricePerMinMicro + 59) / 60
}

// Transcribe transforma áudio em texto (ADR 0011 §1). durationSec vem do Telegram e é a base do
// custo, que entra no mesmo teto mensal. filename precisa ter a extensão do formato (ex.:
// "voz.ogg"). O áudio e o texto nunca são logados.
func (c *Client) Transcribe(ctx context.Context, audio []byte, filename, mime string, durationSec int) (string, error) {
	if !c.cfg.Enabled {
		return "", ErrDisabled
	}
	if c.cfg.TranscribeModel == "" {
		return "", ErrNotConfigured
	}
	if err := c.allow(PurposeTranscribe); err != nil {
		return "", err
	}
	usage, err := c.MonthUsage(ctx)
	if err != nil {
		return "", fmt.Errorf("ai: consultando uso: %w", err)
	}
	if usage.CostMicro >= usage.BudgetMicro {
		return "", ErrBudgetExceeded
	}

	callCtx, cancel := context.WithTimeout(ctx, c.cfg.MediaTimeout)
	defer cancel()
	start := time.Now()
	resp, err := c.oc.Audio.Transcriptions.New(callCtx, openai.AudioTranscriptionNewParams{
		File:     openai.File(bytes.NewReader(audio), filename, mime),
		Model:    c.cfg.TranscribeModel,
		Language: openai.String("pt"),
	})
	latency := time.Since(start)

	rec := sqlcgen.RecordAICallParams{
		Purpose: PurposeTranscribe, Model: c.cfg.TranscribeModel, LatencyMs: clampInt32(latency.Milliseconds()),
		CostMicroUsd: TranscribeCost(durationSec, c.cfg.PriceTranscribePerMin),
	}
	if err != nil {
		kind := errorKind(callCtx, err)
		// o áudio foi enviado: uma falha depois do upload ainda pode ser cobrada; sem resposta,
		// fica só o registro da tentativa, sem custo
		rec.CostMicroUsd = 0
		c.record(ctx, rec, kind)
		c.log.Warn("transcrição falhou", "kind", kind, "latency_ms", rec.LatencyMs)
		return "", fmt.Errorf("%w (%s)", ErrUnavailable, kind)
	}
	text := strings.TrimSpace(resp.Text)
	c.record(ctx, rec, "")
	c.log.Info("chamada à IA", "purpose", PurposeTranscribe, "seconds", durationSec,
		"cost_micro_usd", rec.CostMicroUsd, "latency_ms", rec.LatencyMs)
	return text, nil
}

// errorKind resume a falha para o log e o ai_calls: timeout, http_NNN ou unavailable.
func errorKind(callCtx context.Context, err error) string {
	var apiErr *openai.Error
	switch {
	case errors.As(err, &apiErr):
		return fmt.Sprintf("http_%d", apiErr.StatusCode)
	case errors.Is(callCtx.Err(), context.DeadlineExceeded):
		return "timeout"
	}
	return "unavailable"
}
