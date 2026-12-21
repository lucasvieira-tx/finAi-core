# 0020 — Lançamento por mensagem de voz

- **Fase:** 5
- **Versão:** 0.6.0 (em andamento)
- **Branch:** `feat/f5-audio`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0011

## O que mudou
- Mande uma **mensagem de voz** (ou um arquivo de áudio): o bot transcreve, prepara o lançamento
  e mostra o cartão de confirmação de sempre, com o que ouviu em cima:
  `🎙️ “gastei 45 no mercado ontem no nubank”`.
- Se a transcrição não for um lançamento (ou faltar o valor), o bot mostra o que ouviu e o motivo.
- Áudio acima de 2 minutos é recusado **sem chamar a IA**.
- `/start` e `/ajuda` citam a mensagem de voz.
- Variáveis novas: `OPENAI_TRANSCRIBE_MODEL` e `OPENAI_PRICE_TRANSCRIBE_PER_MIN`.

## Por quê
PRD RF-02 (registro por áudio). ADR 0011 §1.

## Como funciona
- **`ai.Client.Transcribe`:** chama a API de transcrição com idioma `pt`, timeout de 30 s e o
  mesmo teto mensal.
  - **Custo:** duração informada pelo Telegram × preço por minuto, arredondado para cima em
    micro-dólares. É gravado em `ai_calls` com a finalidade `transcribe`.
  - **Falha:** a tentativa é registrada sem custo.
  - O áudio e o texto nunca são logados.
- **`FreeText.InterpretAudio`:** transcreve e segue o caminho do texto livre, com
  `source = audio`. O formato vem do MIME (`AudioFilename`: OGG, MP3, M4A, WAV, WebM, FLAC). O
  áudio **não é guardado**.
- **Limites:** até 2 min e até 10 MB baixados. Uma transcrição com mais de 500 caracteres cai na
  regra do texto livre ("um lançamento por vez").
- **Sem configuração:** sem `OPENAI_TRANSCRIBE_MODEL` (ou com a IA desligada), uma mensagem de voz
  recebe a explicação de como ligar. O resto do bot não muda.
- `TxView.Source` passa a vir no `Get` (base para o 📎 da foto).

| Arquivo | Papel |
|---|---|
| `internal/ai/transcribe.go` | `Transcribe`, `CanTranscribe`, `TranscribeCost` |
| `internal/app/audio.go` | `InterpretAudio`, `Transcriber`, `AudioFilename`, erros do áudio |
| `internal/transport/telegram/freetext.go` | handler de voz e áudio, mensagens de erro |
| `internal/config/config.go` | `OPENAI_TRANSCRIBE_MODEL`, `OPENAI_PRICE_TRANSCRIBE_PER_MIN` |

## Como testar
```bash
make test
```
Cobertos:
- **Custo:** cálculo por segundo e arredondamento.
- **Requisição à OpenAI** (servidor falso): modelo, idioma, nome e tipo do arquivo.
- **Falhas da IA:** sem modelo, IA desligada, teto atingido, HTTP 400 e timeout.
- **App:** transcrição sem espaços sobrando, `source = audio`, transcrição devolvida também
  quando a extração falha; áudio longo e formato inválido sem chamar a IA; transcrição vazia.
- **Config:** o modelo exige o preço.
- **Bot:** cartão com a transcrição escapada e confirmação; erros mostrados ao usuário; falha de
  download.

No Telegram (com a config de áudio): grave "gastei quarenta e cinco no mercado" e confirme.

## Configuração
| Variável | Exemplo | Obrigatória |
|---|---|---|
| `OPENAI_TRANSCRIBE_MODEL` | um modelo de transcrição do painel da OpenAI | não: sem ela, sem áudio |
| `OPENAI_PRICE_TRANSCRIBE_PER_MIN` | `0.006` | sim, se houver o modelo |

## Impactos e limitações
- Sem a transcrição configurada, nada muda.
- Um áudio vira um lançamento só; "gastei 10 no pão e 20 no café" vira um lançamento (o primeiro
  ou a soma, como no texto).
