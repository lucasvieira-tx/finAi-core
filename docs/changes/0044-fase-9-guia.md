# 0044 — Fase 9: guia, operação, segurança e versão 1.1.0

- **Fase:** 9
- **Versão:** 1.1.0
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `docs/f9-guia`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0017

## O que mudou
- `docs/GUIA-DE-USO.md`: seção nova **11. Importar extratos em PDF**, com:
  - a prévia e o que é mascarado;
  - o 🤖 e o resumo, com uma tabela dos botões;
  - o saldo, a fatura do cartão e os repetidos entre extratos;
  - `/importacoes`.

  As seções seguintes foram renumeradas (12 a 14). A importação também entrou na referência
  rápida e nas finalidades do `/uso`.
- `docs/OPERATIONS.md`: "Da 1.0.0 para a 1.1.0" (migration, variáveis, `IMPORT_OWNER_NAMES`, custo)
  e o rollback da 1.1.0 para a 1.0.0.
- `docs/SECURITY.md`: linha **Extratos em PDF**, com:
  - a leitura local, limitada e com `recover`;
  - o PDF não guardado;
  - só as linhas de movimento mascaradas, e só depois do 🤖;
  - o 👁️, a conferência contra a linha original e o ✅ obrigatório.
- `docs/ARCHITECTURE.md`: o fluxo da importação.
- Versão: `VERSION` 1.1.0 e `CHANGELOG` [1.1.0]. Também foram revistos:
  - `deploy/.env.example` (`FINAI_VERSION=1.1.0` e o bloco `IMPORT_*`) e `deploy/README.md`;
  - `README.md`, `CLAUDE.md` e o `ROADMAP`;
  - as versões das 0039 a 0043.

## Por quê
É a última etapa do plano da Fase 9: documentar o que o bot faz e como atualizar a VPS.

## Como testar
É só documentação. Confira os links do sumário do guia e os comandos de "Da 1.0.0 para a 1.1.0".

## Configuração
A tag `v1.1.0` publica as imagens (quem cria é o dono, depois do merge).

## Impactos e limitações
A Fase 9 só termina, pelo "Pronto quando" do roadmap, com um extrato real de cada banco
importado e conferido. Isso depende do primeiro uso na VPS.
