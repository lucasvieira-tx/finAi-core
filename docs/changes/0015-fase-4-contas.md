# 0015 — Contas e cartões, @conta, transferências e saldo com cartões

- **Fase:** 4
- **Versão:** 0.5.0 (em andamento)
- **Branch:** `feat/f4-contas`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0009, 0010

## O que mudou
- **`/contas`**: lista as contas com o `@nome` e a padrão (⭐). Cada conta abre um menu:
  ✏️ Renomear · 💰 Saldo inicial (ou 📅 Fechamento e vencimento, no cartão) · ⭐ Tornar padrão ·
  🗄️ Arquivar. **➕ Nova conta ou cartão** pede o tipo (botões), o nome e, no cartão, os dias de
  fechamento e vencimento (`5 12`).
- **`@conta` nos comandos**: `/gasto 45,90 ifood @nubank`. Vale o nome sem acento e espaço
  (`@bancointer`) ou o começo dele, se for único (`@inter`, `@nu`). Sem `@`, vai para a padrão.
- **Texto livre**: "gastei 45,90 no ifood **no nubank**" já vem na conta certa (a IA passa a receber
  os nomes das contas, ADR 0010 §6). O cartão pendente ganha **🏦 Conta** quando há mais de uma.
- **`/transferir 500 inter nubank`** (origem, destino, descrição opcional; aceita "de … para …").
  Transferência não é receita nem despesa e tem o botão ↩️ Desfazer.
- **`/saldo`**: contas e total como antes; cartões em uma seção própria, com o valor **a pagar**.
  O total soma só as contas (ADR 0010 §5).

## Por quê
PRD RF-05 (CRUD de contas, cartão com fechamento e vencimento, transferência). Plano da Fase 4.

## Como funciona
- **Nome da conta:** até 30 caracteres; o `@nome` (sem acento, espaço e pontuação) é único entre
  as contas ativas.
- **Saldo inicial** pode ser 0 ou negativo (cheque especial). Cartão começa em zero; o "saldo" dele
  é negativo quando há compras e volta a zero com o pagamento (transferência para o cartão).
- **Conta padrão:** trocada numa transação no banco (`postgres.Store.SetDefaultAccount`), sem
  momento em que não exista nenhuma. A padrão não pode ser arquivada.
- **Arquivar** tira a conta do `/saldo`, do `@conta`, do seletor e da lista da IA; os lançamentos
  ficam no extrato.
- O extrato mostra a transferência como `🔁 R$ 500,00 · Transferência` e o cartão
  `Inter → Nubank`.

| Arquivo | Papel |
|---|---|
| `internal/app/accounts.go` | tipos, `CreateAccount`, `ResolveAccount`, `Transfer`, `SetDefault`, `SetPendingAccount`… |
| `internal/transport/telegram/accounts.go` | `/contas`, `/transferir`, botões `acc:*`, perguntas `acc_*` |
| `internal/store/postgres/accounts.go` | troca da conta padrão em transação |
| `internal/store/postgres/queries/accounts.sql`, `transactions.sql` | queries novas; extrato com a conta destino |

## Como testar
```bash
make test
```
Cobertos: criar conta corrente e cartão pelos botões (nome repetido, dias inválidos, perguntas
reabertas), saldo inicial (inválido, negativo), `@conta` exato, por começo, ambíguo e inexistente,
conta pela IA e sugestão inválida, seletor 🏦 (só com mais de uma conta, ✓ atual, voltar, depois de
confirmado), transferência (palavras "de/para", mesma conta, desfazer), `/saldo` com cartões
separados, renomear, dias do cartão, trocar a padrão, arquivar (e a padrão protegida).

No Telegram:
```
/contas → ➕ Nova conta ou cartão → 💳 Cartão de crédito → Nubank → 5 12
/gasto 45,90 ifood @nubank
gastei 30 no uber no nubank
/transferir 500 inter nubank
/saldo
```

## Configuração
Nenhuma (sem migration nova: o schema da Fase 1 já tinha contas e transferências).

## Impactos e limitações
- O texto livre ainda não registra transferências ("transferi 500 pro nubank"): use `/transferir`.
- Fatura (aberta/fechada, vencimento) e pagamento com um toque vêm no `feat/f4-cartao`.
- Não há "desarquivar" pelo bot.
