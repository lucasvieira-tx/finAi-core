# Registro de mudanças detalhado

Cada mudança ou feature relevante tem um arquivo aqui, explicando **o que** mudou, **por quê**
e **como funciona**. O `CHANGELOG.md` é o resumo; estes arquivos são a explicação completa.

Nome: `NNNN-<slug>.md` (numeração sequencial). Use `TEMPLATE.md`.

| # | Mudança | Fase | Versão | Branch |
|---|---|---|---|---|
| 0001 | [Documentação inicial, PRD e decisões](0001-fase-0-documentacao.md) | 0 | 0.1.0 | `claude/gallant-volta-5gkrnf` (escopo: `docs/f0-prd`) |
| 0002 | [Estrutura base do app em Go](0002-fase-1-estrutura-go.md) | 1 | 0.2.0 | `chore/f1-estrutura-go` |
| 0003 | [PostgreSQL, migrations e Docker](0003-fase-1-postgres-migrations.md) | 1 | 0.2.0 | `chore/f1-postgres-migrations` |
| 0004 | [Integração contínua (GitHub Actions)](0004-fase-1-ci.md) | 1 | 0.2.0 | `chore/f1-ci` |
| 0005 | [Plano da Fase 2 e ajustes de fluxo](0005-fase-2-plano.md) | 2 | 0.3.0 | `docs/f2-plano` |
| 0006 | [Bot do Telegram: conexão, whitelist e idempotência](0006-fase-2-telegram-bot.md) | 2 | 0.3.0 | `feat/f2-telegram-bot` |
| 0007 | [Comandos de lançamento](0007-fase-2-comandos-lancamento.md) | 2 | 0.3.0 | `feat/f2-comandos-lancamento` |
| 0008 | [Deploy na VPS: GHCR, compose de produção e guia](0008-fase-2-deploy-vps.md) | 2 | 0.3.0 | `chore/f2-deploy-vps` |
| 0009 | [Plano da Fase 3 (IA no texto)](0009-fase-3-plano.md) | 3 | 0.4.0 | `docs/f3-plano` |
| 0010 | [Cliente da OpenAI, custo, teto mensal e /uso](0010-fase-3-cliente-ia.md) | 3 | 0.4.0 | `feat/f3-cliente-ia` |
| 0011 | [Texto livre com IA, confirmação e categorias aprendidas](0011-fase-3-texto-livre.md) | 3 | 0.4.0 | `feat/f3-texto-livre` |
| 0012 | [Plano da Fase 4 (categorias, contas e edição)](0012-fase-4-plano.md) | 4 | 0.5.0 | `docs/f4-plano` |
| 0013 | [Perguntas do bot respondidas por mensagem](0013-fase-4-respostas.md) | 4 | 0.5.0 | `feat/f4-respostas` |
| 0014 | [Categorias pelo bot](0014-fase-4-categorias.md) | 4 | 0.5.0 | `feat/f4-categorias` |
| 0015 | [Contas, cartões, @conta e transferências](0015-fase-4-contas.md) | 4 | 0.5.0 | `feat/f4-contas` |
| 0016 | [Fatura do cartão, pagamento e parcelamento](0016-fase-4-cartao.md) | 4 | 0.5.0 | `feat/f4-cartao` |
| 0017 | [Editar e excluir lançamentos](0017-fase-4-edicao.md) | 4 | 0.5.0 | `feat/f4-edicao` |
| 0018 | [Plano da Fase 5 (áudio e foto)](0018-fase-5-plano.md) | 5 | 0.6.0 | `docs/f5-plano` |
| 0019 | [O bot recebe voz, áudio, foto e arquivos](0019-fase-5-arquivos.md) | 5 | 0.6.0 | `feat/f5-arquivos` |
| 0020 | [Lançamento por mensagem de voz](0020-fase-5-audio.md) | 5 | 0.6.0 | `feat/f5-audio` |
| 0021 | [Lançamento pela foto do comprovante](0021-fase-5-foto.md) | 5 | 0.6.0 | `feat/f5-foto` |
| 0022 | [Plano da Fase 6 (consultas e relatórios)](0022-fase-6-plano.md) | 6 | 0.7.0 | `docs/f6-plano` |
| 0023 | [/gastos, /receitas e /extrato com período e filtros](0023-fase-6-consultas.md) | 6 | 0.7.0 | `feat/f6-consultas` |
| 0024 | [Perguntas em linguagem natural](0024-fase-6-perguntas.md) | 6 | 0.7.0 | `feat/f6-perguntas` |
| 0025 | [/relatorio do mês com gráficos e insights](0025-fase-6-relatorio.md) | 6 | 0.7.0 | `feat/f6-relatorio` |
| 0026 | [/exportar em CSV e PDF (v0.7.0)](0026-fase-6-exportar.md) | 6 | 0.7.0 | `feat/f6-exportar` |
| 0027 | [Plano da Fase 7 (orçamentos e recorrências)](0027-fase-7-plano.md) | 7 | 0.8.0 | `docs/f7-plano` |
| 0028 | [Agendador próprio](0028-fase-7-agendador.md) | 7 | 0.8.0 | `feat/f7-agendador` |
| 0029 | [Orçamentos por categoria com alertas](0029-fase-7-orcamentos.md) | 7 | 0.8.0 | `feat/f7-orcamentos` |
| 0030 | [Recorrências: contas fixas para confirmar no dia](0030-fase-7-recorrencias.md) | 7 | 0.8.0 | `feat/f7-recorrencias` |
| 0031 | [Resumos da semana e do mês, versão 0.8.0](0031-fase-7-resumos.md) | 7 | 0.8.0 | `feat/f7-resumos` |
| 0032 | [Plano da Fase 8 (robustez e v1.0.0)](0032-fase-8-plano.md) | 8 | 1.0.0 | `docs/f8-plano` |
| 0033 | [Backup automático com cópia externa e ensaio](0033-fase-8-backup.md) | 8 | 1.0.0 | `feat/f8-backup` |
| 0034 | [Observabilidade: /status, aviso de erro e batimento](0034-fase-8-observabilidade.md) | 8 | 1.0.0 | `feat/f8-observabilidade` |
| 0035 | [Limites de mensagens e de IA por minuto](0035-fase-8-limites.md) | 8 | 1.0.0 | `feat/f8-limites` |
| 0036 | [Revisão de segurança e endurecimento](0036-fase-8-seguranca.md) | 8 | 1.0.0 | `chore/f8-seguranca` |
| 0037 | [Guia de operação e versão 1.0.0](0037-fase-8-operacao.md) | 8 | 1.0.0 | `docs/f8-operacao` |
| 0038 | [Guia de uso do bot](0038-guia-de-uso.md) | 9 | 1.0.0 | `docs/guia-de-uso` |
| 0039 | [Plano da Fase 9 (importação de extratos)](0039-fase-9-plano.md) | 9 | 1.1.0 | `docs/f9-plano` |
| 0040 | [Leitura do PDF e máscaras](0040-fase-9-leitura.md) | 9 | 1.1.0 | `feat/f9-leitura` |
| 0041 | [Importação de extratos no bot](0041-fase-9-importacao.md) | 9 | 1.1.0 | `feat/f9-importacao` |
| 0042 | [Revisar a importação por categoria](0042-fase-9-revisao.md) | 9 | 1.1.0 | `feat/f9-revisao` |
| 0043 | [Transferências, saldo e fatura na importação](0043-fase-9-contas.md) | 9 | 1.1.0 | `feat/f9-contas` |
| 0044 | [Guia, operação, segurança e versão 1.1.0](0044-fase-9-guia.md) | 9 | 1.1.0 | `docs/f9-guia` |
| 0045 | [Plano da Fase 10 (painel local)](0045-fase-10-plano.md) | 10 | 1.2.0 | `docs/f10-plano` |
| 0046 | [Base do painel local](0046-fase-10-base.md) | 10 | 1.2.0 | `feat/f10-base` |
| 0047 | [Gráficos e a aba "Para onde vai"](0047-fase-10-graficos.md) | 10 | 1.2.0 | `feat/f10-graficos` |
| 0048 | [Aba Compromissos](0048-fase-10-compromissos.md) | 10 | 1.2.0 | `feat/f10-compromissos` |
| 0049 | [Pontos de atenção](0049-fase-10-atencao.md) | 10 | 1.2.0 | `feat/f10-atencao` |
| 0050 | [Lançamentos, cliques e comentários da IA](0050-fase-10-detalhes.md) | 10 | 1.2.0 | `feat/f10-detalhes` |
| 0051 | [Painel em arquivo pelo bot](0051-fase-10-arquivo.md) | 10 | 1.2.0 | `feat/f10-arquivo` |
| 0052 | [Guia, operação, segurança e versão 1.2.0](0052-fase-10-guia.md) | 10 | 1.2.0 | `docs/f10-guia` |
