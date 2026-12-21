package ai

import (
	"errors"
	"strings"
	"testing"
)

func TestStructuredWithImage(t *testing.T) {
	c, fo, rec := newTestClient(t, completion(`{"kind":"expense","amount":"45,90"}`, "stop", "", 1000, 200), func(cfg *Config) {
		cfg.VisionEnabled = true
		cfg.VisionModel = "modelo-visao"
		cfg.PriceVisionInputPer1M, cfg.PriceVisionOutputPer1M = 1_000_000, 2_000_000
	})
	if !c.CanReadImages() {
		t.Fatal("CanReadImages deveria ser true")
	}
	r := req()
	r.Purpose = "read_receipt"
	r.Image = &Image{Data: []byte("\xff\xd8jpeg"), MIME: "image/jpeg"}
	var a answer
	if err := c.Structured(t.Context(), r, &a); err != nil {
		t.Fatalf("Structured: %v", err)
	}
	body := fo.requests[0]
	if body["model"] != "modelo-visao" {
		t.Errorf("modelo = %v", body["model"])
	}
	msgs, _ := body["messages"].([]any)
	user, _ := msgs[1].(map[string]any)
	parts, _ := user["content"].([]any)
	if len(parts) != 2 {
		t.Fatalf("conteúdo do usuário: %v", user["content"])
	}
	img, _ := parts[1].(map[string]any)
	iu, _ := img["image_url"].(map[string]any)
	if img["type"] != "image_url" || !strings.HasPrefix(iu["url"].(string), "data:image/jpeg;base64,") || iu["detail"] != "high" {
		t.Errorf("parte da imagem: %v", img)
	}
	// 1000 × 1,00/1M + 200 × 2,00/1M = 1000 + 400
	if got := rec.calls[0]; got.Model != "modelo-visao" || got.CostMicroUsd != 1400 || got.Purpose != "read_receipt" {
		t.Errorf("registro: %+v", got)
	}

	u, err := c.MonthUsage(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if u.Calls != 1 || u.CostMicro != 1400 || len(u.ByPurpose) != 1 || u.ByPurpose[0].Purpose != "read_receipt" {
		t.Errorf("uso: %+v", u)
	}
}

func TestStructuredImageDefaultsAndOff(t *testing.T) {
	// sem VisionModel: usa o modelo e os preços do texto
	c, fo, rec := newTestClient(t, completion(`{"kind":"expense","amount":"1"}`, "stop", "", 1000, 200), func(cfg *Config) {
		cfg.VisionEnabled = true
	})
	r := req()
	r.Image = &Image{Data: []byte("png"), MIME: "image/png"}
	var a answer
	if err := c.Structured(t.Context(), r, &a); err != nil {
		t.Fatal(err)
	}
	if fo.requests[0]["model"] != "modelo-teste" || rec.calls[0].CostMicroUsd != 270 {
		t.Errorf("modelo %v custo %d", fo.requests[0]["model"], rec.calls[0].CostMicroUsd)
	}

	// visão desligada: nem chama
	c, fo, rec = newTestClient(t, completion(`{}`, "stop", "", 1, 1), nil)
	if c.CanReadImages() {
		t.Error("CanReadImages deveria ser false")
	}
	if err := c.Structured(t.Context(), r, &a); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("err = %v", err)
	}
	if len(fo.requests) != 0 || len(rec.calls) != 0 {
		t.Error("não deveria chamar nem registrar")
	}
}
