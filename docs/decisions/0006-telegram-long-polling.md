# 0006 — Receber updates do Telegram por long polling

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
O Telegram entrega mensagens ao bot de duas formas:
- **Webhook:** o Telegram faz POST num endpoint HTTPS público. Exige domínio, certificado TLS
  (ou proxy reverso com Let's Encrypt) e uma porta aberta na VPS.
- **Long polling** (`getUpdates`): o próprio app pergunta ao Telegram se há novidades, mantendo
  uma conexão aberta. Não precisa de domínio, TLS nem porta aberta.

É um único usuário, com poucas mensagens por dia.

## Decisão
Começar com **long polling**. O modo fica configurável (`TELEGRAM_MODE=polling|webhook`) e o
código de tratamento é o mesmo nos dois; só muda a entrada. O webhook pode ser ativado no futuro
sem refatoração.

## Alternativas consideradas
- **Webhook desde já:** latência um pouco menor e menos conexões abertas, mas exige domínio,
  TLS e exposição pública da VPS. Não compensa para um único usuário.

## Consequências
- A VPS não expõe nenhuma porta para a internet (o `/healthz` fica só em `127.0.0.1`)
- Só pode haver **uma** instância consumindo o bot por vez (limitação do `getUpdates`). Isso é
  OK para um usuário. Rodar o bot local e na VPS ao mesmo tempo, com o mesmo token, dá conflito:
  use um bot de desenvolvimento separado
- A idempotência por `update_id` (tabela `processed_updates`) protege contra reprocessamento
  após um restart
