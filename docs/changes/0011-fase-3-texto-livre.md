# 0011 — Texto livre com IA: lançamento pendente, confirmação e categorias aprendidas

- **Fase:** 3
- **Versão:** 0.4.0
- **Branch:** `feat/f3-texto-livre`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0008

## O que mudou
Agora dá para escrever normalmente: "gastei 45,90 no ifood ontem". A IA extrai tipo, valor,
data, descrição e categoria; o código valida tudo; o bot cria um lançamento **pendente** e mostra
um cartão com **[✅ Confirmar] [🏷️ Categoria] [❌ Cancelar]**. Só depois do ✅ ele entra no saldo.
Quando você troca a categoria, o bot aprende: a próxima mensagem com a mesma descrição (e o
`/gasto` sem `#tag`) já vem com a categoria escolhida.

```
Você: gastei 45,90 no ifood ontem
Bot:  📝 Confirma este lançamento?
      💸 R$ 45,90 · Delivery (Alimentação)
      ifood · Carteira · ontem 12:00
      [✅ Confirmar] [🏷️ Categoria] [❌ Cancelar]
(🏷️) → Alimentação › · Lazer · Moradia › · …  [◀️ Voltar]
(Alimentação ›) → ✓ Delivery · Mercado · Restaurante · Alimentação (geral)  [◀️ Voltar]
(✅) → ✅ Despesa registrada …  [↩️ Desfazer]
```

## Por quê
Objetivo da Fase 3. PRD RF-02 (texto livre), RF-03 (sugestão de categoria com confirmação) e a
regra "a IA sugere, o usuário confirma" (ADR 0008 §1–§3).

## Como funciona
```
texto → telegram/freetext.go → app.FreeText.Interpret
          1. > 500 caracteres? recusa sem chamar a IA
          2. prompt: data de hoje + dia da semana + lista "tag: nome" das categorias
          3. ai.Client.Structured (schema estrito) → is_transaction, kind, amount, date, description, category_tag
          4. validação no código:
             kind ∈ {expense, income} · amount via money.Parse (texto, nunca float)
             date entre hoje−60 dias e hoje (fora disso: agora) · descrição cortada em 200
          5. app.Ledger.Add(Pending) → categoria: #tag digitada → regra aprendida → sugestão da IA → Outros
        → cartão pendente com botões "lanc:<ação>:<id>[:<categoria>]"
```
- **Data:** "hoje" usa a hora atual; outro dia vira meio-dia daquele dia, longe da virada.
- **Pendentes** não entram no saldo, no extrato nem no `/desfazer` (que agora mira só o último
  *confirmado*). Botão antigo ou clicado duas vezes responde "já foi confirmado" / "foi cancelado".
- **Seletor de categoria:** só mostra categorias do tipo do lançamento; raiz com subcategorias
  abre um segundo nível com "(geral)"; a atual vem com ✓. Só lançamentos pendentes podem trocar
  de categoria (para um confirmado: `/desfazer` e registre de novo).
- **Regras aprendidas** (`category_rules`): chave = tipo + descrição normalizada (minúsculas, sem
  acento e pontuação: "iFood!" → "ifood"); valor = categoria escolhida; `hits` conta os usos.
  A regra só vale para a mesma descrição exata depois da normalização.
- **Falhas da IA** (desligada, teto, fora do ar, resposta estranha) viram uma mensagem que sugere o
  `/gasto`. Texto que não é lançamento recebe uma dica; sem valor, o bot pede para reenviar.
- O `/start` e o `/ajuda` passam a explicar o texto livre.

| Arquivo | Papel |
|---|---|
| `internal/app/freetext.go` | prompt, schema, validação, `Interpret` |
| `internal/app/ledger.go` | `Add` pendente/data, `Confirm`, `Cancel`, `SetCategory`, regras, `RulePattern` |
| `internal/transport/telegram/freetext.go` | handler de texto, cartão, seletor, botões |
| `migrations/00004_regras_categoria.sql` | tabela `category_rules` |
| `internal/store/postgres/queries/rules.sql` e `transactions.sql` | regras; confirmar, cancelar e trocar categoria de pendentes |

## Como testar
```bash
make test
```
Testes com IA falsa e banco real: lançamento pendente fora do saldo/extrato/`/desfazer`,
confirmação, clique repetido, cancelamento, conteúdo do prompt (data e categorias), validação de
cada campo (tag inexistente ou de outro tipo, receita, datas de hoje/futura/antiga/inválida/limite
de 60 dias, descrição longa, sem valor, valor ilegível ou zero, tipo inválido), texto longo sem
chamar a IA, erros da IA, seletor (níveis, ✓, voltar, categoria forjada de outro tipo), regra
aprendida valendo no texto livre e no `/gasto`, `#tag` vencendo a regra e regras separadas por tipo.

No Telegram (com a IA configurada):
```
gastei 45,90 no ifood ontem     → cartão pendente → 🏷️ → Alimentação › → Restaurante → ✅
ifood 30                        → já vem como Restaurante
/gasto 20 ifood                 → Restaurante (regra), sem chamar a IA
oi, tudo bem?                   → dica de como escrever um lançamento
/uso                            → as chamadas aparecem
```

## Configuração
Migration nova `00004` (aplicada na subida). Para o texto livre funcionar, a IA precisa estar
configurada (`OPENAI_API_KEY`, `OPENAI_MODEL` e preços; ver [0010](0010-fase-3-cliente-ia.md)).
Sem ela, o bot responde que a IA está desligada e sugere o `/gasto`.

## Impactos e limitações
- **Rollback para 0.3.0:** as tabelas novas (`ai_calls`, `category_rules`) ficam sem uso e não
  atrapalham; lançamentos ainda pendentes simplesmente não aparecem no 0.3.0.
- Lançamentos pendentes esquecidos ficam no banco (não contam em nada). Limpeza automática fica
  para depois.
- A conta é sempre a padrão (Carteira); escolher a conta pelo texto ("no nubank") é Fase 4.
- Data futura ("amanhã") vira agora: agendamento é assunto de recorrências (Fase 7).
- Um lançamento por mensagem. Perguntas ("quanto gastei com uber?") são Fase 6.
- Não testado contra a API real da OpenAI neste ambiente: a primeira chamada real será na VPS.
  Se a precisão da categoria for ruim com o modelo escolhido, ajustamos o prompt.
