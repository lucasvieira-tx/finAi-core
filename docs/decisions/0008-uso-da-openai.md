# 0008 — Como a IA (OpenAI) é usada

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
A Fase 3 introduz a IA para transformar texto livre ("gastei 45,90 no ifood ontem") em um
lançamento. É preciso definir como a IA é chamada, o que pode ser enviado a ela, como o custo é
controlado e como a resposta é validada. O SDK oficial (`openai-go`) já foi aprovado na ADR 0004.

## Decisão

**1. A IA extrai, o código decide.** A chamada usa *structured outputs* (JSON Schema estrito).
A IA devolve campos em texto, e o código valida cada um:

| Campo | O que a IA devolve | Validação no código |
|---|---|---|
| `is_transaction` | se a mensagem é um lançamento | se `false`, o bot responde com a ajuda |
| `kind` | `income` / `expense` | enum |
| `amount` | o valor **como texto** ("45,90") | `money.Parse`. A IA nunca devolve número em ponto flutuante |
| `date` | `AAAA-MM-DD` (o prompt informa a data de hoje e o dia da semana) | entre hoje − 60 dias e hoje |
| `description` | descrição curta | até 200 caracteres |
| `category_tag` | uma das tags **da lista enviada** | precisa existir; se não existir, cai em "Outros" |

**2. Nada é gravado como confirmado.** O lançamento nasce `pending` e só entra no saldo depois do
✅ (regra do `CLAUDE.md`).

**3. Regras aprendidas antes da IA.** Quando você troca a categoria de um lançamento, o sistema
grava `descrição normalizada → categoria` (`category_rules`). Da próxima vez, a regra vale
*por cima* da sugestão da IA. Isso também vale para `/gasto` sem `#tag`.

**4. O que é enviado à OpenAI:** só o texto da mensagem, a data de hoje e a lista de nomes e tags
das categorias. Nenhum histórico, saldo ou identificador seu. O conteúdo das chamadas não é
logado; só os metadados (modelo, tokens, custo, latência).

**5. Custo sob controle:**
- O modelo é **configurável** (`OPENAI_MODEL`, obrigatório). Você escolhe um modelo
  pequeno/barato no seu painel; não deixo um nome fixo no código, porque a lista da OpenAI muda.
- Os preços por milhão de tokens também vêm da config (`OPENAI_PRICE_INPUT_PER_1M`,
  `OPENAI_PRICE_OUTPUT_PER_1M`), porque mudam com o tempo.
- Cada chamada vira uma linha em `ai_calls` (finalidade, modelo, tokens, custo, latência, sucesso).
- **Teto mensal** (`AI_MONTHLY_BUDGET_USD`, padrão 5): ao atingir o teto, a IA pausa até o mês
  seguinte e o bot avisa; os comandos continuam funcionando.
- `/uso` mostra o gasto do mês com a IA.
- Limite de 500 caracteres por mensagem, `max_tokens` baixo e timeout de 15 s.

**6. Falhas não travam nada:** se a OpenAI falhar, demorar ou o teto for atingido, o bot avisa e
sugere `/gasto`. `AI_ENABLED=false` desliga a IA inteira.

## Alternativas consideradas
- **A IA devolver o valor como número:** risco de float (0,1 + 0,2). Rejeitado: texto +
  `money.Parse`.
- **Few-shot com o histórico** (últimos lançamentos parecidos no prompt): melhora a precisão,
  mas envia mais dados e custa mais tokens. Fica para avaliar depois de usar as regras
  aprendidas.
- **Modelo local:** sem custo por chamada, mas exige uma VPS bem maior. Fora do escopo.

## Consequências
- A VPS precisa alcançar `api.openai.com` e ter a `OPENAI_API_KEY` no `.env`
- Custo previsível e auditável; a precisão melhora com o uso (regras)
- Os testes usam uma OpenAI falsa (httptest); a primeira chamada real será na sua VPS
