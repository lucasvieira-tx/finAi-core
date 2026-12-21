# 0038 — Guia de uso do bot

- **Fase:** — (documentação, depois da Fase 8)
- **Versão:** não lançado (sem mudança de código)
- **Branch:** `claude/gallant-fermi-a6b7dt`
- **Data:** 2026-12-21
- **ADRs relacionadas:** —

## O que mudou
Novo `docs/GUIA-DE-USO.md`: todos os comandos, botões, entradas por texto livre, voz e foto,
formatos de período e de recorrência, mensagens automáticas e uma tabela de referência rápida,
sempre com exemplos. Link no `CLAUDE.md`.

## Por quê
O `/ajuda` lista os comandos com um exemplo só; faltava um lugar com tudo o que o bot aceita.

## Como funciona
Texto tirado do código atual (`internal/transport/telegram`, `internal/app/period.go`,
`internal/app/recurrences.go`): nomes de botões, usos e mensagens são os mesmos do bot.

## Como testar
Mandar no bot alguns exemplos do guia e conferir que a resposta bate.

## Configuração
Nenhuma.

## Impactos e limitações
Precisa ser atualizado quando um comando ou botão mudar.
