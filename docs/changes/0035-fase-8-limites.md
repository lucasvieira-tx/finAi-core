# 0035 — Limites de uso: mensagens e chamadas à IA por minuto

- **Fase:** 8
- **Versão:** 1.0.0 (em andamento)
- **Branch:** `feat/f8-limites`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0003, 0016 (§3)

## O que mudou
- **Mensagens:** até `RATE_LIMIT_MESSAGES` (30) updates do dono por minuto (mensagens, áudios,
  fotos e botões). Passou, o bot responde **uma vez** "Calma, recebi muitas mensagens em pouco
  tempo…" e ignora o resto até a janela liberar. Um botão apertado nesse meio recebe o mesmo aviso
  (senão fica "carregando" no app).
- **IA:** até `RATE_LIMIT_AI` (20) chamadas por minuto, somando texto, voz, foto e insights.
  Passou, a chamada falha com `ai.ErrRateLimited` antes de tocar o banco ou a OpenAI. O texto livre
  responde "Muitas mensagens para a IA neste minuto…" (com a dica dos comandos), e o `/relatorio`
  sai sem insights. O teto mensal em US$ continua valendo.
- `0` desliga cada limite.

## Por quê
Um loop (ex.: um encaminhamento em massa, um cliente com defeito) não pode queimar o teto da IA
nem travar o bot. ADR 0016 §3 e o risco "custo da IA fora de controle".

## Como funciona
- **`internal/ratelimit`:** `Window` é uma janela deslizante com os horários dos eventos aceitos
  (`Allow()`); recusados não contam. Sem biblioteca nova; seguro para uso concorrente; `nil` ou
  limite 0 aceita tudo.
- **Dispatcher:** `SetRateLimit(n)` (montado no `main.go`). O limite fica depois da whitelist
  (estranhos não gastam o limite do dono) e antes de marcar o update como processado. Os jobs usam
  `Notify` e não passam por aqui.
- **IA:** `ai.Config.RateLimitPerMinute`. `ErrRateLimited` embrulha `ErrUnavailable`, então todo
  lugar que já trata "IA indisponível" trata o limite sem mudar. O log registra um Warn com a
  finalidade (`purpose`), sem conteúdo.

| Arquivo | Papel |
|---|---|
| `internal/ratelimit/ratelimit.go` | a janela deslizante |
| `internal/transport/telegram/dispatcher.go` | limite de mensagens e `MsgRateLimited` |
| `internal/ai/client.go`, `transcribe.go` | limite de chamadas e `ErrRateLimited` |
| `internal/transport/telegram/freetext.go`, `report.go` | mensagens do limite da IA |
| `internal/config/config.go`, `cmd/finai/main.go` | variáveis e montagem |

## Como testar
```bash
make test
```
O que os testes cobrem: a janela (limite, saída do evento mais antigo exatamente após 1 minuto,
desligada, concorrência); o dispatcher (3 atendidas, 1 aviso, botão com aviso, ignorados não
marcados, nova rajada avisa de novo); a IA (a 3ª chamada com limite 2 não chega à OpenAI nem é
registrada; `errors.Is(err, ErrUnavailable)`; transcrição também conta).

## Configuração
| Variável | Padrão | Para quê |
|---|---|---|
| `RATE_LIMIT_MESSAGES` | `30` | updates do dono por minuto (0 = sem limite) |
| `RATE_LIMIT_AI` | `20` | chamadas à IA por minuto (0 = sem limite) |

## Impactos e limitações
- Em memória: um reinício zera as janelas (não há como burlar o teto mensal, que é do banco).
- As mensagens ignoradas pelo limite **não** são processadas depois: é preciso reenviar.
- **Rollback para 0.8.0:** seguro.
