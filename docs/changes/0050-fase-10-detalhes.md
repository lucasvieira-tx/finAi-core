# 0050 — Fase 10: lançamentos, cliques e comentários da IA

- **Fase:** 10
- **Versão:** 1.2.0 (planejada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `feat/f10-detalhes`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0018 §2, §3 e §5, 0013

## O que mudou
- Nova aba **Lançamentos**: a lista do mês com os filtros de conta e categoria, mais o tipo
  (despesas, receitas, transferências) e um trecho da descrição, em páginas de 50.
- **Os cliques levam aos lançamentos:**
  - barra de categoria e ponto de atenção com categoria ou descrição abrem a lista filtrada;
  - o nome da categoria na tabela continua abrindo as subcategorias;
  - um mês nos gráficos abre aquele mês.
- **Comentários da IA** na Visão geral: o botão "Gerar comentários" chama o `app.Insights` do
  `/relatorio`. A IA recebe só os totais do mês e das categorias, nunca descrições nem contas.
  O resultado fica em memória por mês, e abrir a página não chama a IA.

## Por quê
ADR 0018 §3 (aba Lançamentos, cliques) e §5 (IA só quando pedida).

## Como funciona
- `Ledger.Find` (o mesmo do `/extrato` filtrado) com `Filter{Period, Kind, CategoryID,
  AccountID, Text}`. O texto tem até 40 caracteres; um texto maior é ignorado.
- Os links entre abas levam só mês, conta e categoria. Texto, tipo e página valem só dentro da
  aba Lançamentos.
- O botão de comentários manda `POST /painel/comentarios`, o único `POST` do painel:
  - aceito só com o cookie, `Sec-Fetch-Site: same-origin`, `Origin` local (se houver) e o token
    anti-CSRF do formulário (SHA-256 do token do painel, comparado em tempo constante);
  - o corpo é limitado a 4 KB e o tempo, a 30 s;
  - responde com 303 de volta para a Visão geral.
- Erros da IA viram uma mensagem na página: desligada, teto atingido, limite por minuto,
  resposta inútil ou indisponível. Sem a IA ligada (`OPENAI_API_KEY`), o botão não aparece e o
  `POST` responde 405.
- `searchText` (o trecho usado nos links de atenção) passou a ser a primeira palavra da
  descrição com 3 letras ou mais.

## Como testar
`go test ./internal/dashboard/ -run 'Transactions|Comments'`. No painel: clique numa barra de
categoria e em "Gerar comentários" (com a IA ligada).

## Configuração
Nenhuma nova. Os comentários usam a IA já configurada e contam no `/uso` como `insights`.

## Impactos e limitações
- Os comentários se perdem quando o app reinicia (ficam só em memória).
- Os comentários são do mês inteiro, sem os filtros de conta e categoria.
