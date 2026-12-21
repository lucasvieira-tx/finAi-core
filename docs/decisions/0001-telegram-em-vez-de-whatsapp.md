# 0001 — Telegram em vez de WhatsApp

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas

## Contexto
O README original previa WhatsApp via Twilio ou WhatsApp Business API, que exigem conta
Business verificada, têm custo por conversa, impõem templates e a janela de 24h para mensagens
ativas, além de não terem botões tão flexíveis.

## Decisão
Usar a **Telegram Bot API**.

## Consequências
- Gratuito, sem aprovação, configurado em minutos com o @BotFather
- Teclados inline (botões de confirmar/corrigir) e comandos `/` nativos
- O bot pode enviar mensagens a qualquer momento (resumos, alertas)
- Recebe voz (OGG/Opus), fotos e documentos com download simples
- O usuário é identificado pelo `user_id` numérico (whitelist), não pelo telefone
