# 0024 — Perguntas em linguagem natural

- **Fase:** 6
- **Versão:** 0.7.0 (em andamento)
- **Branch:** `feat/f6-perguntas`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0008, 0013

## O que mudou
- **Pergunte por texto ou por voz:** "quanto gastei com uber esse mês?", "quanto recebi em
  novembro?", "em que gastei semana passada?", "quais foram meus gastos com mercado?". O bot
  responde com o mesmo resumo do `/gastos`, marcado com 🔎. O cabeçalho mostra o período e os
  filtros que ele entendeu.
- **Lista:** se a pergunta pede os lançamentos ("quais foram…"), a resposta é o extrato filtrado,
  com paginação e ✏️ Editar.
- **Avisos:** uma categoria ou conta que não existe não trava a resposta. Ela aparece como aviso
  ("⚠️ não achei a categoria #viagem, mostrei todas").
- **Ajuda:** `/start` e `/ajuda` mostram um exemplo de pergunta.

## Por quê
PRD, seção "Onde a IA entra", item 5. ADR 0013 §4.

## Como funciona
- **Schema:** a extração do texto livre ganha `intent` (`transaction`, `question` ou `other`) e o
  objeto `query`, com `metric`, `kind`, `from`, `to`, `category_tag`, `account` e `text`. Continua
  sendo **uma chamada** por mensagem. O teto de saída subiu de 300 para 400 tokens.
- **`FreeText.Understand` e `UnderstandAudio`:** devolvem `Outcome{Tx | Question}`.
  - `Interpret` e `InterpretAudio` continuam existindo para quem só quer lançamentos, e recusam
    perguntas com `ErrNotATransaction`.
  - `intent` vazio é tratado como lançamento.
- **Validação do `query`** (`app/question.go`): nunca devolve erro; o que não vale é corrigido ou
  vira aviso.
  - **Métrica:** desconhecida vira `total`.
  - **Datas:** inválidas viram o mês atual; invertidas são trocadas; o futuro é cortado; acima de
    2 anos, fica com os 2 anos mais recentes e um aviso.
  - **Categoria e conta:** passam pelas mesmas buscas do `/gastos`; se não existirem, viram aviso.
  - **Texto:** até 40 caracteres.
- **Resposta:** montada pelo código, com `Ledger.Summarize` ou `Ledger.Find`. **A IA não recebe
  nenhum valor** e não escreve a resposta, então não pode inventar números.

| Arquivo | Papel |
|---|---|
| `internal/app/question.go` | `Question`, schema e validação do `query` |
| `internal/app/freetext.go` | `intent` no schema e no prompt, `Understand`, `Outcome` |
| `internal/app/audio.go` | `UnderstandAudio` |
| `internal/transport/telegram/freetext.go` | `outcomeReply`, `answerReply` |

## Como testar
```bash
make test
```
O que os testes cobrem:
- **App:**
  - a pergunta vira filtro sem gravar lançamento;
  - o prompt e o schema têm `intent`;
  - avisos de categoria e conta;
  - datas invertidas e no futuro;
  - período inválido vira o mês atual;
  - métrica desconhecida e texto longo;
  - limite de 2 anos;
  - `Interpret` recusa perguntas;
  - `intent = other`.
- **Bot:**
  - resposta com total e o botão 📋;
  - lista com o extrato filtrado;
  - aviso de categoria inexistente;
  - pergunta por voz;
  - `other` com a mensagem de sempre.

No Telegram: "quanto gastei com uber esse mês?" e "quais foram meus gastos com mercado em
novembro?".

## Configuração
Nenhuma.

## Impactos e limitações
- O prompt da extração cresce cerca de 300 tokens por mensagem. Com os preços do `.env.example`,
  isso dá menos de US$ 0,0001 por mensagem.
- A qualidade da interpretação na API real ainda não foi conferida (fica para a VPS).
- Comparar dois períodos numa pergunta ("gastei mais em novembro ou dezembro?") está fora desta
  fase. A resposta mostra o período e a comparação com o anterior.
