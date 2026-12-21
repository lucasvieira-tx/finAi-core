# 0013 — Perguntas do bot respondidas por mensagem (ADR 0009)

- **Fase:** 4
- **Versão:** 0.5.0 (em andamento)
- **Branch:** `feat/f4-respostas`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0009

## O que mudou
Base para as ações que pedem um texto depois de um botão (renomear categoria, nome da conta,
novo valor de um lançamento). O bot pergunta com **resposta forçada** (o Telegram já abre o campo
de resposta citando a pergunta) e guarda o que está esperando na tabela nova `pending_inputs`.
Ainda não há uma pergunta visível para o usuário: elas chegam nos próximos branches da fase.

## Por quê
ADR 0009. Botões não carregam texto, e a resposta precisa sobreviver a um restart.

## Como funciona
```
handler → c.Ask(ctx, Reply{Text, Placeholder}, Input{Action, TargetID, Payload})
            1. apaga perguntas abertas da mesma ação (e as vencidas)
            2. envia com ForceReply e guarda (chat, message_id) → ação, alvo, vence em 10 min
mensagem que responde à pergunta (reply_to_message) →
            ação registrada com d.HandleReply(action, fn) → fn(ctx, c, input)
            nil       → fecha a pergunta
            UserError → o erro volta como uma nova pergunta da mesma ação (é só responder de novo)
            vencida   → "⌛ Essa pergunta expirou. Toque no botão de novo."
```
- Só conta a **resposta à pergunta**. Texto solto continua indo para o texto livre; um comando
  continua sendo comando, mesmo respondendo à pergunta.
- Pergunta para uma ação que deixou de existir (ex.: depois de uma atualização) é descartada e a
  mensagem segue como texto comum.
- `Client.Send` passa a devolver o id da mensagem enviada (necessário para casar a resposta).

| Arquivo | Papel |
|---|---|
| `migrations/00005_perguntas_abertas.sql` | tabela `pending_inputs` |
| `internal/store/postgres/queries/inputs.sql` | criar, ler, apagar, substituir |
| `internal/transport/telegram/dispatcher.go` | `Ctx.Ask`, `HandleReply`, `SetInputs`, roteamento |
| `internal/transport/telegram/client.go`, `request.go` | `ForceReply`/`Placeholder`, `ReplyToMessageID` |

## Como testar
```bash
make test
```
Testes com uma pergunta de exemplo (memória e banco real): pergunta com resposta forçada e sem
botões, texto solto e resposta a outra mensagem ignorados, resposta inválida reenviada como nova
pergunta, pergunta substituída deixa de valer, resposta fecha a pergunta, comando na resposta,
expiração, ação sem handler e ação antiga.

## Configuração
Migration nova `00005` (aplicada na subida). Nenhuma variável nova.

## Impactos e limitações
- Perguntas vencidas e não respondidas são apagadas na próxima pergunta, não por um job.
- Só uma pergunta aberta por ação de cada vez (a nova substitui a anterior).
