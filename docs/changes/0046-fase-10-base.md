# 0046 — Fase 10: base do painel local

- **Fase:** 10
- **Versão:** 1.2.0 (planejada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `feat/f10-base`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0018 (Aceita em 2026-12-22), 0003, 0013

## O que mudou
O painel passa a existir: com `DASHBOARD_ENABLED=true`, o `/painel` no bot manda um link para
`http://127.0.0.1:8080/painel`, que abre a aba **Visão geral** no navegador da máquina. A aba
traz os KPIs do mês (receitas, despesas, sobra e taxa de poupança, patrimônio, reserva em meses,
comprometido), cada um com a variação vs. o mês anterior e vs. a média de 3 meses, e o patrimônio
por conta. Filtros de mês, conta e categoria na própria página. A ADR 0018 foi aceita e o PRD
ganhou o RF-11.

## Por quê
PRD RF-11 (ADR 0018): ver a vida financeira de uma vez, sem expor nada na internet.

## Como funciona
- **`app.Ledger.Dashboard(ctx, DashboardQuery{Month, AccountID, CategoryID})`** (`app/dashboard.go`):
  - uma consulta traz as receitas e despesas confirmadas e já ocorridas dos 12 meses até o mês
    pedido (`queries/dashboard.sql`, `DashboardRows`);
  - os totais, as categorias (raiz; subcategorias com filtro de categoria), os maiores gastos,
    "onde você mais gasta" e o calendário são calculados no app;
  - `AccountMonthlyFlows` dá o saldo de cada conta no fim de cada mês (patrimônio);
  - `Commitments`: faturas (fechada a pagar e aberta), `FutureInstallments` (parcelas futuras),
    recorrências dos próximos 30 dias e a projeção do saldo.
- **Definições** como na ADR 0018 §3: só confirmados e já ocorridos; transferências fora.
- **`internal/dashboard`:**
  - `Handler`: confere o `Host` (127.0.0.1, localhost ou ::1, qualquer porta);
  - `?t=<token>` vira um cookie `HttpOnly`/`SameSite=Strict` de 12 h e redireciona sem o token;
  - sem cookie válido ou com token errado: `404` com texto neutro;
  - cabeçalhos em toda resposta: CSP estrita (`default-src 'none'`, sem nada inline), `nosniff`,
    `no-referrer`, `no-store`, `DENY` para frames;
  - só `GET`.
- Templates (`html/template`), CSS e JS embutidos com `embed`. Claro e escuro por
  `prefers-color-scheme`, cores do conjunto validado para daltonismo. Sem JS tudo funciona: os
  filtros têm o botão Aplicar.
- `httpserver.Server.Mount(prefix, h)` monta o painel no servidor que já existe.
- Bot: `telegram.RegisterDashboard` (`/painel`) com o link em `<a>` e em `<code>`.
- `CSP`: `form-action 'self'` (e não `'none'`, como na ADR): os filtros são um formulário `GET`
  para o próprio painel.

## Como testar
- `go test ./internal/dashboard/ ./internal/app/ -run Dashboard` (o de app precisa do banco).
- Local: `DASHBOARD_ENABLED=true` no `.env`, `make run`, mande `/painel` no bot e abra o link.
  Abra `http://127.0.0.1:8080/painel` numa janela anônima: tem que dar 404.

## Configuração
- `DASHBOARD_ENABLED` (padrão `false`), `DASHBOARD_TOKEN` (vazio = um novo a cada início; senão
  ≥ 32 caracteres) e `DASHBOARD_URL` (padrão `http://127.0.0.1:8080`).
- `.env.example`: `HTTP_ADDR=127.0.0.1:8080` para o `make run`. Os compose passam
  `HTTP_ADDR=":8080"` para dentro do container (o `ports` publica só em 127.0.0.1). Fora do
  Docker, com o painel ligado e um endereço aberto para a rede, o app avisa no log.
- Sem migration.

## Impactos e limitações
- Só a aba Visão geral nesta etapa; gráficos e as outras abas vêm nas próximas.
- O cookie não é `Secure`: o painel é `http://127.0.0.1`, e o token já é o segredo.
- Compromissos e projeção ignoram os filtros (são de todas as contas).
