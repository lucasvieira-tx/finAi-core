# 0019 — O bot recebe voz, áudio, foto e arquivos

- **Fase:** 5
- **Versão:** 0.6.0 (em andamento)
- **Branch:** `feat/f5-arquivos`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0011, 0012

## O que mudou
- O bot passa a receber mensagem de voz, arquivo de áudio, foto e imagem enviada como arquivo.
  Antes, toda mensagem sem texto era ignorada.
- Enquanto ainda não há leitura (ela vem nas próximas branches), o bot responde:
  "🎙️ Ainda não entendo áudio…", "📷 Ainda não leio fotos…" e "📄 Ainda não leio PDF. Mande um
  print do comprovante…". Outros arquivos recebem uma mensagem genérica.
- Tabela `attachments` para os comprovantes (migration **`00006`**, ADR 0012), ainda sem uso.

## Por quê
Base da Fase 5: o áudio (`feat/f5-audio`) e a foto (`feat/f5-foto`) usam isto.

## Como funciona
- **`Request.Media`:** tipo, `file_id`, MIME, tamanho e duração. A legenda vai em
  `Request.Caption` (e em `Text`) e nunca vira comando.
- **Versão da foto:** a maior com o maior lado até 1600 px. Se nenhuma couber, a menor (ADR 0011
  §2).
- **Imagem como arquivo:** só JPEG, PNG ou WebP. O resto é `MediaFile`.
- **Roteamento:** `d.HandleMedia(kind, h)`. Antes do handler, o bot manda "digitando…".
- **Resposta a pergunta:** um arquivo que responde a uma pergunta do bot (ADR 0009) não é
  tratado como a resposta.
- **Download:** `c.Download(ctx, maxBytes)` usa `getFile` e o link de download. O tamanho é
  conferido duas vezes: o que o Telegram informa e o que de fato chega. Os erros
  (`ErrDownload`, `ErrFileTooLarge`) **nunca** levam a URL nem o texto da biblioteca, porque o
  link contém o token do bot.
- **`attachments`:**
  - Os bytes ficam em `data`. A regra `data` presente ⇔ `deleted_at` vazio é garantida no banco.
  - Só aceita `image/jpeg`, `image/png` e `image/webp`.
  - Há um índice por `sha256` para o aviso de comprovante repetido.
  - Queries: `CreateAttachment`, `GetTransactionAttachment` (vale qualquer parcela do grupo),
    `FindAttachmentBySHA256`, `SetAttachmentFileID` e `PurgeDeletedAttachments` (apaga os bytes
    de lançamentos excluídos antes de uma data).

| Arquivo | Papel |
|---|---|
| `internal/transport/telegram/media.go` | `Media`, `parseMedia`, `HandleMedia`, `Ctx.Download`, download do cliente real |
| `internal/transport/telegram/request.go` | `Request.Media`/`Caption` |
| `migrations/00006_comprovantes.sql` | tabela `attachments` |
| `internal/store/postgres/queries/attachments.sql` | queries dos comprovantes |

## Como testar
```bash
make test
```
Cobertos: leitura de cada tipo (voz, áudio, foto, foto grande demais, imagem PNG como arquivo,
PDF), legenda com "/" não vira comando, roteamento com "digitando…", limite de tamanho, mensagens
para tipos sem handler, arquivo em resposta a uma pergunta, download real contra um servidor falso
da Bot API (sucesso, tamanho informado e real acima do limite, erros sem o token), queries de
`attachments` (mime inválido, bytes obrigatórios, sumiço com o lançamento excluído, limpeza).

## Configuração
Nenhuma. A migration `00006` roda sozinha na subida.

## Impactos e limitações
- Nesta branch o bot ainda não lê áudio nem foto, só avisa.
