# 0039 — Plano da Fase 9: importação de extratos em PDF

- **Fase:** 9
- **Versão:** 1.1.0 (planejada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `docs/f9-plano`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0017 (Aceita em 2026-12-22), 0008, 0010, 0011

## O que mudou
ADR 0017 como Proposta e o plano da Fase 9 no `ROADMAP.md`: importar extratos de conta e
faturas de cartão em PDF. O texto é lido no próprio bot, os dados pessoais são mascarados antes
da IA (com prévia do que vai ser enviado) e os lançamentos entram numa importação pendente,
confirmada de uma vez. Sem código.

## Por quê
O histórico só começa quando o bot passa a ser usado, e lançar meses de várias contas à mão não
é viável. O dono só tem os extratos em PDF, sem senha, e quer que o mínimo de dado pessoal vá
para a OpenAI.

## Como funciona
Ver a ADR 0017: leitura local com `ledongthuc/pdf`, filtro de linhas de movimento, máscaras
(CPF, CNPJ, cartão, conta, e-mail, telefone, chave Pix, o próprio nome, nomes em Pix), 👁️ prévia,
estruturação e categoria pela IA com validação (o valor tem que estar escrito na linha), repetidos,
transferências entre contas, ajuste de saldo e fatura de cartão.

## Como testar
Ler a ADR e o plano. Se estiver de acordo, aprovar: a ADR passa a *Aceita* e a Fase 9 começa por
`feat/f9-leitura`.

## Configuração
Nenhuma nesta mudança. Planejadas: `IMPORT_ENABLED`, `IMPORT_OWNER_NAMES`, `IMPORT_MAX_LINES`.

## Impactos e limitações
PDF escaneado, PDF com senha, OFX/CSV e leitores por banco ficam fora da fase.
