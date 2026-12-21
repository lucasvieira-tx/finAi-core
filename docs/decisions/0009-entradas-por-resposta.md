# 0009 — Entradas em duas etapas por resposta à mensagem do bot

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
Até a Fase 3, tudo cabe em uma mensagem (`/gasto 45 ifood`) ou em botões. A Fase 4 traz ações
que pedem um texto depois de um botão: renomear uma categoria, dar nome a uma conta nova,
editar o valor, a descrição ou a data de um lançamento. Botões não carregam texto, então o bot
precisa lembrar "o que estou esperando" entre duas mensagens.

## Decisão
- O bot pede o texto com uma mensagem de **resposta forçada** do Telegram (`ForceReply`: o app
  abre o campo de resposta já citando a pergunta), por exemplo "✏️ Novo valor para *ifood*:".
- O que se espera fica numa tabela nova **`pending_inputs`**: `message_id` da pergunta do bot,
  a ação (`edit_amount`, `rename_category`, `new_account_name`…), o alvo (id) e o prazo
  (**10 minutos**).
- Só vale a mensagem que **responde à pergunta** (`reply_to_message`). Texto solto continua
  indo para o texto livre/IA, então não existe um "modo" escondido que mude o que uma mensagem
  comum faz.
- Respondida, vencida ou substituída por outra pergunta do mesmo tipo, a entrada é apagada.
  Resposta inválida (ex.: valor ilegível) mostra o erro e mantém a pergunta aberta.
- Fica no banco (e não em memória) para sobreviver a um restart.

## Alternativas consideradas
- **Comandos com tudo nos argumentos** (`/editar 123 valor 50`): sem estado, mas você teria que
  saber o id do lançamento. Continua existindo para o que é natural em uma linha
  (`/categoria nova Pets`, `/transferir 500 nubank carteira`).
- **Estado de conversa genérico** (a próxima mensagem, qualquer que seja, é a resposta): mais
  simples de usar, mas uma mensagem de gasto mandada no meio viraria "nome da conta". Rejeitado.
- **Estado em memória:** some num restart e no meio de um deploy. Rejeitado.

## Consequências
- Uma migration nova e um passo a mais no roteamento: resposta a pergunta aberta → handler da
  pergunta; senão, o fluxo atual
- Perguntas vencidas respondem "essa pergunta expirou, toque no botão de novo"
- Serve também para as próximas fases (ex.: ajustar o texto transcrito de um áudio)
