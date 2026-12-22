# 0051 — Fase 10: painel em arquivo pelo bot

- **Fase:** 10
- **Versão:** 1.2.0 (planejada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `feat/f10-arquivo`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0018 §6

## O que mudou
- `/painel arquivo [mês] [resumido]` envia o painel do mês como um arquivo `.html`. Exemplos:
  `/painel arquivo`, `/painel arquivo mês passado`, `/painel arquivo 03/2026 resumido`.
- O `/painel` ganhou os botões **📄 Arquivo do mês** e **📄 Resumido** (`pnl:aamm` e `pnl:aammr`).
- O arquivo traz as abas Visão geral, Para onde vai, Compromissos e Atenção, com os mesmos
  gráficos SVG. Abre em qualquer navegador, inclusive no celular e sem internet.

## Por quê
ADR 0018 §6: ver o painel longe da máquina que roda o finAi, sem expor o servidor.

## Como funciona
- `dashboard.Handler.RenderFile(ctx, mês, resumido)` usa os mesmos templates com `File=true`:
  - CSS e JS ficam dentro do arquivo;
  - a CSP vai numa `<meta>`: sem rede, sem formulários;
  - não há links para o servidor, nem o token, nem a aba Lançamentos, nem o botão da IA.
- As abas são `<div class="tabpanel" id="aba-…">`, trocadas pelo `#geral`/`#gastos`/… no JS.
  O `id` difere do hash para a página não rolar até a âncora. Sem JS, aparecem uma depois da
  outra.
- **Resumido:**
  - tira as descrições (maiores gastos só com dia, categoria e valor; contas fixas a vencer sem
    nome), a lista de lugares, a tabela de contas e o nome dos cartões nas faturas;
  - tira os pontos de atenção que citam descrições (recorrência mais cara, fora do padrão,
    assinatura);
  - ficam os KPIs, as categorias, os gráficos, os compromissos em valores e o calendário.
- O arquivo completo avisa na legenda que tem descrições ("cuidado ao repassar").

## Como testar
`go test ./internal/dashboard/ -run RenderFile` e
`./internal/transport/telegram/ -run DashboardFile`. No bot: `/painel` → 📄.

## Configuração
Nenhuma nova: precisa de `DASHBOARD_ENABLED=true`.

## Impactos e limitações
- O arquivo é uma foto do momento em que foi gerado (o rodapé diz quando).
- O Telegram guarda o arquivo na conversa, como já acontece com o `/exportar`.
- O plano previa os 10 maiores lançamentos **por categoria** no arquivo. Ficou igual ao painel
  (os 10 maiores do mês): por categoria, o arquivo crescia muito e repetia o que a aba Para onde
  vai já mostra. A lista completa continua no `/exportar`.
