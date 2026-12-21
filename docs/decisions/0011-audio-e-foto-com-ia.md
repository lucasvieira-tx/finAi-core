# 0011 — Áudio e foto de comprovante com a IA

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
A Fase 5 cobre o PRD RF-02 (registro por áudio) e RF-03 (registro por foto de comprovante). O
texto livre já funciona: a IA extrai os campos, o código valida e o lançamento nasce pendente
(ADR 0008). Falta decidir:
- como a voz vira texto;
- como a foto vira lançamento;
- o que vai para a OpenAI;
- quanto isso pode custar.

O SDK `openai-go` (ADR 0004) já cobre transcrição e imagens. Não entra nenhuma biblioteca nova.

## Decisão

**1. Áudio → texto → fluxo de hoje.** A mensagem de voz (OGG/Opus do Telegram) é baixada e
enviada à API de transcrição da OpenAI.
- O texto transcrito segue **pelo mesmo caminho** do texto livre (`FreeText.Interpret`), com
  `source = audio`.
- O cartão de confirmação mostra o que foi entendido: `🎙️ "gastei 45 no mercado ontem"`. Assim
  você percebe na hora uma transcrição errada.
- Vale para mensagem de voz e para arquivo de áudio enviado.
- O áudio **não é guardado**: depois da transcrição, os bytes são descartados.

**2. Foto → extração direta.** A foto vai para o modelo de chat **com a imagem**, com o mesmo
esquema de *structured outputs* e validação de cada campo da ADR 0008. O que muda:
- **Campos extras:** `is_receipt` (é um comprovante?) e `merchant` (o estabelecimento, que vira
  a descrição).
- **Data:** a do comprovante. A validação aceita até 1 ano para trás (no texto livre o limite
  são 60 dias), porque é comum lançar um comprovante antigo. Data no futuro ou ilegível vira hoje.
- **Legenda:** o texto que acompanha a foto ("no nubank", "#mercado", "3x") entra como dica, com
  prioridade sobre o que a IA ler na imagem.
- **Formatos:** foto comum e imagem enviada como arquivo (JPEG, PNG ou WebP). **PDF fica de fora**
  nesta fase (ver alternativas).
- **Tamanho:** do Telegram, pego a versão da foto com o maior lado até 1600 px. Comprovante não
  precisa de mais que isso, e cada pixel a mais custa tokens.
- Se não for um comprovante, o bot diz isso e pede uma foto mais nítida, ou que você escreva
  o lançamento.

**3. Configuração (todas opcionais; sem elas, áudio ou foto ficam desligados e o bot avisa):**

| Variável | Para quê |
|---|---|
| `OPENAI_TRANSCRIBE_MODEL` | Modelo de transcrição. Sem ela, o áudio fica desligado |
| `OPENAI_PRICE_TRANSCRIBE_PER_MIN` | US$ por minuto de áudio, para o custo no `ai_calls` |
| `OPENAI_VISION_MODEL` | Modelo para a foto. Padrão: o `OPENAI_MODEL`, que precisa aceitar imagem |
| `AI_VISION_ENABLED` | `false` desliga só a foto (padrão `true`) |

Como na ADR 0008, nenhum nome de modelo fica fixo no código.

**4. Custo.** Áudio e foto entram no **mesmo teto mensal** (`AI_MONTHLY_BUDGET_USD`) e no `/uso`,
separados por finalidade: `transcribe` e `read_receipt`.
- **Áudio:** o custo é a duração (informada pelo Telegram) × o preço por minuto. Funciona com
  qualquer modelo de transcrição.
- **Foto:** o custo vem dos tokens que a OpenAI informa, como no texto.

**5. Limites.**
- **Voz:** até 2 minutos. Acima disso, o bot pede uma mensagem mais curta e não chama a IA.
- **Imagem:** até 10 MB. O Telegram já limita o download de arquivos de bot a 20 MB.
- **Transcrição:** até 500 caracteres. Mais longa que isso vale a mesma regra do texto livre:
  um lançamento por vez.
- **Tempo:** 30 s por chamada para áudio e foto (`AI_TIMEOUT` continua valendo para o texto).
  Enquanto processa, o bot mostra "digitando…" no chat.
- **Álbum com várias fotos:** cada foto vira um lançamento pendente separado.

**6. Privacidade.** Vão para a OpenAI só o áudio (ou a imagem), a legenda, a data de hoje e as
listas de categorias e contas, como no texto. A imagem vai **inteira**: um comprovante pode ter
os últimos dígitos do cartão, CPF ou nome. Não há como tirar isso antes sem outra IA. O conteúdo
(áudio, imagem, transcrição, resposta) **nunca é logado**; só os metadados.

**7. Comprovante repetido.** Se já existir um lançamento confirmado ou pendente com o mesmo
valor, na mesma data e com descrição parecida, o cartão avisa
`⚠️ Parece repetido: R$ 45,90 em 20/12 · ifood`. O aviso não bloqueia nada: você decide.

## Alternativas consideradas
- **Transcrição local (whisper.cpp na VPS):** sem custo por chamada, mas exige CPU e RAM bem
  maiores, uma imagem Docker muito maior e um modelo para atualizar. Rejeitado por enquanto: o
  custo por minuto de áudio é baixo para um usuário.
- **OCR local (Tesseract) + IA só no texto:** mais barato por foto, mas erra muito em cupom
  fiscal, foto torta e PIX em tela escura, e adiciona uma dependência de sistema. Rejeitado.
- **Aceitar PDF (comprovante de PIX e boleto):** é comum, mas exige converter o PDF em imagem
  (outra dependência) ou extrair o texto dele (biblioteca nova). Fica para uma fase seguinte,
  com ADR própria. Até lá, um print da tela funciona.
- **Mostrar o texto transcrito e pedir confirmação antes de extrair:** um passo a mais em todo
  áudio. Rejeitado: o cartão já mostra a transcrição, e ❌ Cancelar resolve.

## Consequências
- Registrar por voz e por foto fica com o mesmo cartão, botões e regras do texto
- O custo por lançamento sobe na foto (imagem custa mais tokens que texto); o teto mensal segura
- A VPS precisa baixar arquivos de `api.telegram.org/file/…`, que já é alcançável. A URL contém o
  token do bot e **nunca é logada**
- Os testes usam a OpenAI falsa (httptest) e arquivos de exemplo; a primeira chamada real será
  na sua VPS
