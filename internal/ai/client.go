// Package ai encapsula as chamadas à OpenAI (ADR 0008): saída estruturada (JSON Schema estrito),
// teto de custo mensal, timeout e registro de cada chamada em ai_calls (sem o conteúdo).
//
// Este pacote só garante que a resposta é um JSON no formato pedido. Validar o significado
// (valor, data, categoria) é papel de quem chama.
package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"

	"github.com/lucasvieira-tx/finAi-core/internal/ratelimit"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Erros de Structured. Todos podem ser tratados com errors.Is.
var (
	ErrDisabled       = errors.New("ia desligada")
	ErrBudgetExceeded = errors.New("teto mensal de custo da ia atingido")
	ErrUnavailable    = errors.New("ia indisponível")
	ErrRefused        = errors.New("ia recusou a solicitação")
	ErrTruncated      = errors.New("resposta da ia cortada")
	ErrInvalidOutput  = errors.New("resposta da ia fora do formato")
	ErrNotConfigured  = errors.New("recurso da ia não configurado")
	// ErrRateLimited: passou de RateLimitPerMinute (ADR 0016 §3). Embrulha ErrUnavailable, então
	// quem trata "IA indisponível" já trata este também.
	ErrRateLimited = fmt.Errorf("%w: limite de chamadas por minuto", ErrUnavailable)
)

// Recorder grava e soma chamadas (implementado por sqlcgen.Queries).
type Recorder interface {
	RecordAICall(ctx context.Context, arg sqlcgen.RecordAICallParams) error
	AIUsageByPurposeSince(ctx context.Context, since time.Time) ([]sqlcgen.AIUsageByPurposeSinceRow, error)
}

// Config do cliente. Preços e teto em micro-dólares.
type Config struct {
	Enabled            bool
	APIKey             string
	Model              string
	PriceInputPer1M    int64
	PriceOutputPer1M   int64
	MonthlyBudgetMicro int64
	Timeout            time.Duration // padrão 15s
	// Áudio (ADR 0011). Sem TranscribeModel, Transcribe devolve ErrNotConfigured.
	TranscribeModel       string
	PriceTranscribePerMin int64         // micro-dólares por minuto de áudio
	MediaTimeout          time.Duration // áudio e imagem; padrão 30s
	// Imagem (ADR 0011 §2). VisionModel vazio = Model (com os mesmos preços).
	VisionEnabled          bool
	VisionModel            string
	PriceVisionInputPer1M  int64
	PriceVisionOutputPer1M int64
	// RateLimitPerMinute: no máximo tantas chamadas (texto, voz, foto, insights) por minuto;
	// 0 = sem limite. O teto mensal em US$ vale à parte.
	RateLimitPerMinute int
	BaseURL            string           // vazio = API oficial; usado nos testes
	Location           *time.Location   // fuso para "início do mês"
	Now                func() time.Time // relógio; nil = time.Now
}

// Client chama a OpenAI.
type Client struct {
	cfg Config
	oc  openai.Client
	rec Recorder
	log *slog.Logger

	limit *ratelimit.Window
}

// New cria o cliente. Com cfg.Enabled=false, Structured sempre devolve ErrDisabled.
func New(cfg Config, rec Recorder, log *slog.Logger) *Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.MediaTimeout <= 0 {
		cfg.MediaTimeout = 30 * time.Second
	}
	if cfg.VisionModel == "" {
		cfg.VisionModel = cfg.Model
		cfg.PriceVisionInputPer1M, cfg.PriceVisionOutputPer1M = cfg.PriceInputPer1M, cfg.PriceOutputPer1M
	}
	if cfg.Location == nil {
		cfg.Location = time.UTC
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	opts := []option.RequestOption{option.WithAPIKey(cfg.APIKey), option.WithMaxRetries(1)}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
	}
	return &Client{
		cfg: cfg, oc: openai.NewClient(opts...), rec: rec, log: log,
		limit: ratelimit.New(cfg.RateLimitPerMinute, time.Minute, cfg.Now),
	}
}

// allow aplica o limite por minuto. Fica antes da consulta do teto: uma rajada não chega nem a
// tocar o banco.
func (c *Client) allow(purpose string) error {
	if c.limit.Allow() {
		return nil
	}
	c.log.Warn("limite de chamadas à IA por minuto atingido", "purpose", purpose)
	return ErrRateLimited
}

// Enabled indica se a IA está ligada.
func (c *Client) Enabled() bool { return c.cfg.Enabled }

// CanReadImages indica se a leitura de imagens (comprovantes) está ligada.
func (c *Client) CanReadImages() bool { return c.cfg.Enabled && c.cfg.VisionEnabled }

// PurposeReadReceipt é a finalidade da leitura de comprovantes (foto).
const PurposeReadReceipt = "read_receipt"

// PurposeInsights é a finalidade dos insights do /relatorio.
const PurposeInsights = "insights"

// PurposeImport é a finalidade da importação de extratos (ADR 0017 §4).
const PurposeImport = "import"

// Image é uma imagem enviada junto com o texto do usuário.
type Image struct {
	Data []byte
	MIME string // image/jpeg, image/png ou image/webp
}

// Request é uma chamada de saída estruturada.
type Request struct {
	Purpose         string         // gravado em ai_calls (ex.: "extract_transaction")
	System          string         // instruções
	User            string         // conteúdo do usuário
	SchemaName      string         // [a-zA-Z0-9_-], até 64
	Schema          map[string]any // JSON Schema (subset do strict mode: todos os campos required, additionalProperties=false)
	MaxOutputTokens int64          // padrão 800
	Image           *Image         // opcional: usa o modelo de imagem e o timeout de mídia
	Timeout         time.Duration  // opcional: substitui o timeout (respostas grandes, como a importação)
}

// Structured faz a chamada e decodifica o JSON da resposta em out (campos desconhecidos = erro).
func (c *Client) Structured(ctx context.Context, req Request, out any) error {
	if !c.cfg.Enabled {
		return ErrDisabled
	}
	model, priceIn, priceOut, timeout := c.cfg.Model, c.cfg.PriceInputPer1M, c.cfg.PriceOutputPer1M, c.cfg.Timeout
	user := openai.UserMessage(req.User)
	if req.Image != nil {
		if !c.cfg.VisionEnabled {
			return ErrNotConfigured
		}
		model, priceIn, priceOut, timeout = c.cfg.VisionModel, c.cfg.PriceVisionInputPer1M, c.cfg.PriceVisionOutputPer1M, c.cfg.MediaTimeout
		url := "data:" + req.Image.MIME + ";base64," + base64.StdEncoding.EncodeToString(req.Image.Data)
		user = openai.UserMessage([]openai.ChatCompletionContentPartUnionParam{
			openai.TextContentPart(req.User),
			openai.ImageContentPart(openai.ChatCompletionContentPartImageImageURLParam{URL: url, Detail: "high"}),
		})
	}
	if err := c.allow(req.Purpose); err != nil {
		return err
	}
	usage, err := c.MonthUsage(ctx)
	if err != nil {
		return fmt.Errorf("ai: consultando uso: %w", err)
	}
	if usage.CostMicro >= usage.BudgetMicro {
		return ErrBudgetExceeded
	}
	if req.MaxOutputTokens <= 0 {
		req.MaxOutputTokens = 800
	}

	if req.Timeout > 0 {
		timeout = req.Timeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	resp, err := c.oc.Chat.Completions.New(callCtx, openai.ChatCompletionNewParams{
		Model: model,
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(req.System),
			user,
		},
		ResponseFormat: openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{
				JSONSchema: shared.ResponseFormatJSONSchemaJSONSchemaParam{
					Name:   req.SchemaName,
					Strict: openai.Bool(true),
					Schema: req.Schema,
				},
			},
		},
		MaxCompletionTokens: openai.Int(req.MaxOutputTokens),
	})
	latency := time.Since(start)

	rec := sqlcgen.RecordAICallParams{Purpose: req.Purpose, Model: model, LatencyMs: clampInt32(latency.Milliseconds())}
	if err != nil {
		kind := "unavailable"
		if errors.Is(callCtx.Err(), context.DeadlineExceeded) {
			kind = "timeout"
		}
		var apiErr *openai.Error
		if errors.As(err, &apiErr) {
			kind = fmt.Sprintf("http_%d", apiErr.StatusCode)
		}
		c.record(ctx, rec, kind)
		c.log.Warn("chamada à IA falhou", "purpose", req.Purpose, "kind", kind, "latency_ms", rec.LatencyMs)
		return fmt.Errorf("%w (%s)", ErrUnavailable, kind)
	}

	rec.InputTokens = clampInt32(resp.Usage.PromptTokens)
	rec.OutputTokens = clampInt32(resp.Usage.CompletionTokens)
	rec.CostMicroUsd = Cost(resp.Usage.PromptTokens, resp.Usage.CompletionTokens, priceIn, priceOut)

	failure := func(kind string, e error) error {
		c.record(ctx, rec, kind)
		c.log.Warn("resposta da IA rejeitada", "purpose", req.Purpose, "kind", kind)
		return e
	}
	if len(resp.Choices) == 0 {
		return failure("invalid_output", ErrInvalidOutput)
	}
	choice := resp.Choices[0]
	switch {
	case choice.Message.Refusal != "":
		return failure("refused", ErrRefused)
	case choice.FinishReason == "length":
		return failure("truncated", ErrTruncated)
	}

	dec := json.NewDecoder(bytes.NewReader([]byte(choice.Message.Content)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return failure("invalid_output", fmt.Errorf("%w: %v", ErrInvalidOutput, err)) //nolint:errorlint // só a mensagem
	}

	c.record(ctx, rec, "")
	c.log.Info("chamada à IA", "purpose", req.Purpose, "input_tokens", rec.InputTokens,
		"output_tokens", rec.OutputTokens, "cost_micro_usd", rec.CostMicroUsd, "latency_ms", rec.LatencyMs)
	return nil
}

// record grava a chamada; uma falha aqui é logada mas não derruba a operação do usuário.
func (c *Client) record(ctx context.Context, p sqlcgen.RecordAICallParams, errKind string) {
	p.Success = errKind == ""
	if errKind != "" {
		p.ErrorKind = &errKind
	}
	// contexto próprio: registrar mesmo se o do usuário já tiver expirado
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := c.rec.RecordAICall(rctx, p); err != nil {
		c.log.Error("falha ao registrar chamada à IA", "err", err)
	}
}

// Usage é o consumo do mês corrente.
type Usage struct {
	Enabled     bool
	Calls       int64
	CostMicro   int64
	BudgetMicro int64
	MonthStart  time.Time
	ByPurpose   []PurposeUsage // maior custo primeiro
}

// PurposeUsage é o consumo de uma finalidade (ex.: "transcribe").
type PurposeUsage struct {
	Purpose   string
	Calls     int64
	CostMicro int64
}

// MonthUsage soma as chamadas desde o início do mês (no fuso configurado).
func (c *Client) MonthUsage(ctx context.Context) (Usage, error) {
	now := c.cfg.Now().In(c.cfg.Location)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, c.cfg.Location)
	rows, err := c.rec.AIUsageByPurposeSince(ctx, start)
	if err != nil {
		return Usage{}, err
	}
	u := Usage{Enabled: c.cfg.Enabled, BudgetMicro: c.cfg.MonthlyBudgetMicro, MonthStart: start}
	for _, r := range rows {
		u.Calls += r.Calls
		u.CostMicro += r.CostMicroUsd
		u.ByPurpose = append(u.ByPurpose, PurposeUsage{Purpose: r.Purpose, Calls: r.Calls, CostMicro: r.CostMicroUsd})
	}
	return u, nil
}

func clampInt32(v int64) int32 {
	switch {
	case v < 0:
		return 0
	case v > 1<<31-1:
		return 1<<31 - 1
	}
	return int32(v)
}
