# 0006 — Bot do Telegram: conexão, whitelist e idempotência

- **Fase:** 2
- **Versão:** 0.3.0 (em andamento)
- **Branch:** `feat/f2-telegram-bot`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0001, 0004, 0006

## O que mudou
O app passa a se conectar a um bot do Telegram por long polling. Ele atende **só** o
`TELEGRAM_ALLOWED_USER_ID`, nunca processa o mesmo update duas vezes e responde a `/start` e
`/ajuda`. O menu de comandos do Telegram (o botão "/" no app) é publicado automaticamente.

## Por quê
PRD RNF-01 (só o usuário autorizado), RNF-09 (idempotência), RNF-08 (privacidade nos logs) e a
base para os comandos de lançamento (próximo branch).

## Como funciona

```
Telegram ──getUpdates──▶ go-telegram/bot ──▶ Bot.handle ──parseUpdate──▶ Request
                                                                           │
Dispatcher.Dispatch: whitelist → idempotência (processed_updates) → recover → rota
                                                                           │
                                   comando (/x) | callback (prefixo:dados) | texto livre
                                                                           │
                                                      handler ──▶ Client (Send/Edit/AnswerCallback)
```

| Arquivo (`internal/transport/telegram/`) | Papel |
|---|---|
| `request.go` | Converte o update da biblioteca no `Request` interno (texto, comando, args, callback). Ignora mensagens editadas, de canal e sem texto |
| `dispatcher.go` | Whitelist, idempotência, recover de pânico, roteamento, `UserError` (mensagem que pode ser mostrada ao usuário) e `Ctx` (atalhos `Reply`, `Edit`, `Answer`) |
| `client.go` | Interface `Client` + implementação sobre a biblioteca (HTML, sem preview de links, teclado inline) |
| `bot.go` | `NewBot` valida o token; `Run` remove um webhook antigo, publica o menu e faz o long polling até o contexto ser cancelado |
| `basic.go` | `/start` e `/ajuda` (a lista sai dos comandos registrados) |

**Decisões de implementação:**
- **A biblioteca é só transporte.** Os handlers dependem de `Request`/`Client`, não da
  go-telegram/bot, e os testes não precisam de rede.
- **Idempotência "no máximo uma vez":** o `update_id` é gravado *antes* do handler rodar. Uma
  reentrega após um restart nunca duplica um lançamento. Se o handler falhar, você recebe a
  mensagem de erro e pode repetir o comando.
- **Usuário não autorizado:** nenhuma resposta, só um `WARN` no log com o `user_id`. Isso ajuda
  a descobrir o seu ID na primeira configuração.
- **Erros:** um `UserError` mostra a mensagem dele; qualquer outro erro é logado e você vê
  "Algo deu errado". Um pânico num handler não derruba o app.
- **Privacidade:** os logs registram a rota (`/gasto`), nunca o texto da mensagem. O token
  nunca aparece em erros (testado).
- **HTTP e bot em paralelo** (`runAll` no `main`): se um falhar, o outro é encerrado e o
  processo sai com erro, para o Docker reiniciar.

## Como testar
```bash
make test   # inclui um teste de ponta a ponta contra um "Telegram falso" (httptest)
```
Com um bot real: preencha `TELEGRAM_BOT_TOKEN` e `TELEGRAM_ALLOWED_USER_ID` no `.env`, rode
`make run` e mande `/start` ao bot.

## Configuração
| Variável | Obrigatória | Padrão |
|---|---|---|
| `TELEGRAM_BOT_TOKEN` | sim | — |
| `TELEGRAM_ALLOWED_USER_ID` | sim | — |
| `TELEGRAM_MODE` | não | `polling` (único valor aceito por enquanto) |
| `TELEGRAM_POLL_TIMEOUT` | não | `50s` (5s–60s) |

## Impactos e limitações
- Agora `finai migrate` também exige as variáveis do Telegram (a config é uma só).
- **Não testado contra o Telegram real** nesta sessão (a rede do ambiente não alcança
  `api.telegram.org`). O fluxo foi validado contra um servidor falso com o mesmo protocolo. O
  primeiro teste real será com o seu bot.
- Só uma instância por token (limitação do long polling): use um bot separado para
  desenvolvimento local.
- A tabela `processed_updates` cresce sem limite (uma linha pequena por mensagem). A limpeza
  periódica entra junto com o scheduler (Fase 7).
