# 0010 — Cliente da OpenAI, custo por chamada, teto mensal e /uso

- **Fase:** 3
- **Versão:** 0.4.0 (em andamento)
- **Branch:** `feat/f3-cliente-ia`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0008

## O que mudou
Entra o pacote `internal/ai`, a única porta de saída para a OpenAI. Toda chamada pede uma
resposta em **JSON Schema estrito**, tem tempo-limite, fica registrada na tabela nova `ai_calls`
com tokens e custo, e é bloqueada quando o gasto do mês chega ao teto. O comando novo `/uso`
mostra quanto a IA já custou no mês. Nenhuma funcionalidade usa a IA ainda: isso chega no
`feat/f3-texto-livre`.

## Por quê
PRD RF-02 e RNF de custo previsível; ADR 0008 (OpenAI com saída estruturada, teto mensal,
degradação graciosa). A base precisa existir antes da extração de texto livre.

## Como funciona
```
quem chama (texto livre, depois áudio/foto)
   │  ai.Request{Purpose, System, User, SchemaName, Schema}
   ▼
ai.Client.Structured(ctx, req, &out)
   1. IA desligada?          → ErrDisabled          (não chama, não registra)
   2. gasto do mês ≥ teto?    → ErrBudgetExceeded    (não chama, não registra)
   3. Chat Completions com response_format json_schema strict, timeout AI_TIMEOUT, 1 retry
   4. registra em ai_calls: modelo, tokens, custo, latência, sucesso/tipo de erro
   5. decodifica com DisallowUnknownFields → ErrInvalidOutput se não bater com o schema
```
- **Erros de negócio** (o chamador decide a mensagem): `ErrDisabled`, `ErrBudgetExceeded`,
  `ErrUnavailable` (timeout, rede, HTTP 4xx/5xx), `ErrRefused` (o modelo recusou),
  `ErrTruncated` (resposta cortada por limite de tokens), `ErrInvalidOutput`.
- **Custo** em micro-dólares (`int64`, 1 US$ = 1.000.000), calculado com os preços que você
  configura e arredondado para cima. Exemplo: 1.000 tokens de entrada a US$ 0,15/1M + 200 de saída
  a US$ 0,60/1M = 270 micro-US$.
- **"Mês"** é o mês civil no fuso `APP_TIMEZONE` (dia 1º 00:00 em São Paulo).
- O registro em `ai_calls` usa `context.WithoutCancel`: mesmo uma chamada cancelada por timeout
  entra na conta. Nada do conteúdo (texto enviado ou resposta) é gravado ou logado, só números.
- O pacote não sabe nada de Telegram nem de lançamentos; recebe um `Recorder` (o `Store`).

| Arquivo | Papel |
|---|---|
| `internal/ai/client.go` | `Client`, `Config`, `Structured`, `MonthUsage`, erros |
| `internal/ai/usd.go` | `ParseUSD("0,15")`, `FormatUSD(40000)` → "US$ 0,04", `Cost` |
| `migrations/00003_chamadas_ia.sql` | tabela `ai_calls` |
| `internal/store/postgres/queries/ai.sql` | `RecordAICall`, `AIUsageSince` |
| `internal/transport/telegram/usage.go` | comando `/uso` |
| `internal/config` | variáveis `OPENAI_*` e `AI_*` |

## Como testar
```bash
make test
```
Os testes usam um servidor falso no lugar da OpenAI e cobrem: formato da requisição (schema
estrito, modelo, chave no header), cálculo do custo, cada tipo de falha (recusa, resposta
cortada, JSON inválido, campo a mais, HTTP 500 e 401, timeout) sempre registrada, teto que
bloqueia **antes** de chamar, IA desligada, início do mês no fuso local, gravação e soma de
`ai_calls` no banco real, validação da configuração e o texto do `/uso` (normal, teto atingido,
desligada).

No Telegram:
```
/uso   → 🤖 IA em dezembro
         0 chamadas · US$ 0,00 de US$ 5,00 (0%)
```
Sem `OPENAI_API_KEY`, o `/uso` avisa que a IA está desligada.

## Configuração
| Variável | Padrão | Observação |
|---|---|---|
| `OPENAI_API_KEY` | vazio | **Segredo.** Sem ela a IA fica desligada e o bot segue só com comandos |
| `OPENAI_MODEL` | — | Obrigatória com a chave. Um modelo pequeno com structured outputs |
| `OPENAI_PRICE_INPUT_PER_1M` | — | Obrigatória com a chave. US$ por 1M tokens de entrada (`0.15` ou `0,15`) |
| `OPENAI_PRICE_OUTPUT_PER_1M` | — | Obrigatória com a chave. US$ por 1M tokens de saída |
| `AI_MONTHLY_BUDGET_USD` | `5` | Teto do mês |
| `AI_TIMEOUT` | `15s` | Entre 1s e 60s |
| `AI_ENABLED` | `true` | `false` desliga mesmo com a chave |
| `OPENAI_BASE_URL` | vazio | Opcional, para proxy/API compatível |

O modelo e os preços ficam por sua conta porque mudam com frequência: copie da página de preços
da OpenAI. O teto interno é uma segunda barreira; configure também um limite de gasto no projeto
da OpenAI. Migration nova `00003` (aplicada sozinha com `MIGRATE_ON_START=true`).

## Impactos e limitações
- O custo é uma estimativa a partir dos preços configurados; a fatura da OpenAI é a fonte da
  verdade. Preço errado no `.env` = `/uso` errado.
- O teto é checado antes de cada chamada, então a última chamada do mês pode passar um pouco dele.
- Chamadas que falham antes de responder (timeout, rede) contam com custo zero.
- Ainda não verificado contra a API real da OpenAI (o ambiente de desenvolvimento não a alcança):
  o primeiro teste real acontece na VPS.
