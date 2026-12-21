# 0007 — Comandos de lançamento: /gasto, /receita, /saldo, /extrato, /desfazer, /categorias

- **Fase:** 2
- **Versão:** 0.3.0 (em andamento)
- **Branch:** `feat/f2-comandos-lancamento`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0002, 0005

## O que mudou
O bot passa a registrar e consultar lançamentos por comando. É o primeiro uso real do finAi,
ainda sem IA.

| Comando | O que faz |
|---|---|
| `/gasto 45,90 ifood #delivery` | Registra uma despesa na conta padrão, agora, com a categoria da `#tag` (sem tag: **Outros**). A resposta traz um botão **↩️ Desfazer** |
| `/receita 5000 salário #salario` | Igual, para receitas |
| `/saldo` | Saldo de cada conta (e o total, quando houver mais de uma) |
| `/extrato` | 10 lançamentos por página, do mais recente ao mais antigo, com botões ◀️ ▶️ que editam a própria mensagem |
| `/desfazer` | Mostra o último lançamento registrado e pede confirmação (✅ Sim / Não) |
| `/categorias` | Lista as categorias e as suas `#tags`. *Não estava no plano da fase*: entrou porque, sem ele, não há como descobrir as tags. É só leitura; a edição de categorias continua na Fase 4 |

**Formatos de valor aceitos:** `45` · `45,9` · `45,90` · `1.234,56` · `1234,56` · `R$ 10` ·
`45.90` (ponto como decimal com 1–2 casas) · `1.234` (ponto como milhar). Máximo R$ 100 milhões.

**Tags:** sem acento, sem espaço, sem diferença entre maiúsculas e minúsculas: `#educacao`,
`#EDUCAÇÃO` e `#app_de_transporte` funcionam. Uma tag é procurada só entre as categorias do
tipo certo (a tag de uma receita não serve para uma despesa).

## Por quê
Fase 2 do roadmap. Atende PRD RF-01 (comando estruturado), RF-06 (`/saldo`, `/extrato`), RF-07
(`/desfazer`) e RNF-02 (centavos).

## Como funciona
```
transport/telegram/ledger.go   parse dos argumentos, mensagens, botões
          │  (interface Ledger)
app/ledger.go                  regras: conta padrão, resolução de #tag, descrição, paginação
          │  (interface LedgerStore)
store/postgres (sqlc)          AccountBalances, ListTransactionViews, SoftDeleteTransaction…
domain/money                   Parse/Format de reais ↔ centavos
```
- Lançamentos por comando entram **confirmados**, com `source=command` (não há sugestão da IA a
  confirmar).
- O **saldo** é calculado no banco: saldo inicial + receitas − despesas ± transferências,
  contando só lançamentos confirmados, não excluídos e já ocorridos.
- **Desfazer** é exclusão lógica (`deleted_at`): o dado continua no banco, só some do saldo e
  do extrato. Clicar duas vezes responde "já foi desfeito".
- **Datas** são exibidas no fuso `APP_TIMEZONE`: "hoje 14:32", "ontem 22:30" ou "18/12/2026".
- Todo texto vindo do usuário é escapado (HTML) antes de entrar nas mensagens.

## Como testar
```bash
make test
```
Os testes cobrem: 16 formatos válidos e 17 inválidos de valor, formatação BRL, resolução de tags
(acentos, maiúsculas, tipo errado, inexistente), saldo após lançar e desfazer, paginação (3
páginas, botões certos, página inválida), fluxo completo pelo bot contra o banco real, `/desfazer`
com Sim e Não, clique repetido, mensagens de erro e `/ajuda` com todos os comandos.

No Telegram:
```
/receita 5000 salário #salario
/gasto 45,90 ifood #delivery
/saldo        → Carteira: R$ 4.954,10
/extrato
/desfazer
```

## Configuração
Nenhuma variável nova.

## Impactos e limitações
- Data sempre "agora" e conta sempre a padrão (Carteira). Datas ("ontem") e escolha de conta
  chegam com a IA (Fase 3) e com as contas (Fase 4).
- Se duas subcategorias de pais diferentes tiverem o mesmo nome, a tag é recusada como ambígua
  (hoje isso não acontece com as categorias padrão).
- O `/desfazer` atua no último lançamento **registrado**, não no de data mais recente.
