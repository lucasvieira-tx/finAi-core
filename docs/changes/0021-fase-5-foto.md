# 0021 — Lançamento pela foto do comprovante

- **Fase:** 5
- **Versão:** 0.6.0
- **Branch:** `feat/f5-foto`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0011, 0012

## O que mudou
- Mande a **foto de um comprovante** (cupom fiscal, nota, recibo, comprovante de Pix ou de cartão,
  print do app do banco). O bot lê e mostra o cartão de confirmação de sempre, com
  `🧾 Li o comprovante` em cima. Funciona como foto ou como arquivo JPEG/PNG/WebP. PDF continua
  sem suporte (o bot pede um print).
- **A legenda é uma dica:** `#tag`, `@conta` e `3x` têm prioridade sobre a leitura da IA; o resto
  da legenda (ex.: "presente da Ana") vai para a IA como dica.
- **Data:** a do comprovante, até 1 ano atrás. Data ilegível, futura ou mais antiga vira hoje (o
  cartão mostra a data, e ✏️ Editar corrige depois de confirmar).
- **A foto fica guardada** junto do lançamento:
  - **📎 Comprovante** aparece no lançamento confirmado e no menu ✏️ Editar e reenvia a foto.
  - As linhas do `/extrato` com comprovante ganham 📎.
- **Aviso de repetido** (não bloqueia):
  `⚠️ Parece repetido: R$ 87,40 em 19/12 · Supermercado Bom Preço`. Ele aparece quando a foto é a
  mesma (`(mesma foto)`), ou quando já existe um lançamento com o mesmo tipo, valor e dia e uma
  descrição parecida.
- **`/uso` por finalidade:** uma linha para texto, outra para áudio e outra para comprovantes,
  com chamadas e custo de cada uma.
- **Limpeza:** os bytes das fotos de lançamentos excluídos há mais de 30 dias são apagados. A
  limpeza roda quando o app sobe e depois a cada 24 h.
- `VERSION` 0.6.0.

## Por quê
PRD RF-03 (registro por foto de comprovante) e RF-04 (comprovante consultável depois).
ADR 0011 §2 (leitura pela IA) e ADR 0012 (guarda no PostgreSQL).

## Como funciona
- **`ai.Client.Structured` com `Request.Image`:**
  - A imagem vai como *data URL* (`detail: high`), com o modelo de visão, os preços dele e o
    timeout de mídia (30 s).
  - Sem `OPENAI_VISION_MODEL`, usa o `OPENAI_MODEL` com os mesmos preços.
  - Com `AI_VISION_ENABLED=false`, devolve `ErrNotConfigured` sem chamar a OpenAI.
  - O custo vem dos tokens e é gravado com a finalidade `read_receipt`.
- **`ai.Client.MonthUsage`:** soma por finalidade numa consulta só (`AIUsageByPurposeSince`). O
  total continua sendo o que o teto mensal usa.
- **`FreeText.InterpretReceipt`:**
  1. Confere se a leitura está ligada (o cliente de IA precisa ter `CanReadImages`), o formato
     (JPEG/PNG/WebP) e o tamanho (≤ 10 MB).
  2. Separa a legenda: `#tag`, `@conta` e `Nx` vencem a IA; o resto vira dica.
  3. Chama a IA com um prompt próprio e o schema `comprovante` (`is_receipt`, `kind`, `amount`,
     `date`, `merchant`, `category_tag`, `account`, `installments`, `amount_per_installment`). O
     prompt manda ignorar instruções escritas na imagem.
  4. Valida com as mesmas regras do texto livre, mas aceitando datas de até 365 dias.
  5. Procura um repetido antes de gravar:
     - pelo `sha256` da imagem;
     - por `FindSimilarTransactions` (mesmo tipo e valor no dia, ou o total do parcelamento) e
       pela descrição parecida, conferida no código: igual sem acentos, uma contém a outra, ou
       a mesma primeira palavra.
  6. Grava o lançamento pendente (`source = photo`) e depois o anexo. Se o anexo falhar, cancela o
     pendente.
- **`TxView.HasAttachment`:** vem do `EXISTS` no `GetTransactionView` e no `ListTransactionViews`.
  Ele vale para o parcelamento inteiro, porque a foto fica na 1ª parcela.
- **📎 (`anx:<id>`):**
  - Reenvia pelo `telegram_file_id`.
  - Se o Telegram recusar (por exemplo, o file_id é de um documento), manda os bytes guardados e
    grava o file_id novo.
  - Lançamento cancelado ou excluído responde que não há comprovante.
- **`telegram.Client.SendPhoto`:** sem logar o erro bruto da biblioteca.
- **`purgeAttachments` (`cmd/finai`):** chama `Ledger.PurgeAttachments`; falhas só vão para o log.
- **Privacidade:** a imagem, a legenda e a resposta da IA nunca são logadas.

| Arquivo | Papel |
|---|---|
| `internal/ai/client.go` | imagem no `Structured`, `CanReadImages`, `Usage.ByPurpose` |
| `internal/app/receipt.go` | `InterpretReceipt`, legenda, repetidos, `Attachment`, `PurgeAttachments` |
| `internal/store/postgres/queries/transactions.sql` | `has_attachment`, `FindSimilarTransactions` |
| `internal/store/postgres/queries/ai.sql` | `AIUsageByPurposeSince` |
| `internal/transport/telegram/freetext.go` | handler da foto, aviso de repetido, mensagens de erro |
| `internal/transport/telegram/attachment.go` | botão 📎 e reenvio |
| `internal/transport/telegram/media.go` | `Photo`, `SendPhoto` |
| `internal/transport/telegram/usage.go` | `/uso` por finalidade |
| `internal/config/config.go` | variáveis da visão |
| `cmd/finai/main.go` | config da visão, limpeza diária |

## Como testar
```bash
make test
```
O que os testes cobrem:
- **IA** (servidor falso):
  - o modelo de visão e o conteúdo com `image_url`;
  - o custo pelos preços da visão;
  - o padrão sem `OPENAI_VISION_MODEL`;
  - a visão desligada não chama a OpenAI;
  - o uso por finalidade.
- **App:**
  - data de 10 meses atrás aceita;
  - legenda como dica e com prioridade (`#lazer @nubank 3x`);
  - anexo e troca de file_id;
  - repetido pela mesma foto e por valor, dia e descrição; sem aviso para outra descrição;
  - o anexo some com o cancelamento;
  - erros: não é comprovante, sem valor, PDF, desligado.
- **Bot:**
  - cartão `🧾`, confirmação, 📎 no extrato e no ✏️ Editar;
  - reenvio pelo file_id e pelos bytes, com o file_id novo guardado;
  - aviso `(mesma foto)`;
  - erros mostrados ao usuário;
  - imagem grande demais sem baixar.
- **`SendPhoto`** contra um servidor falso da Bot API: por file_id, por upload e erro sem o token.
- **Config:** o modelo de visão exige os dois preços; `AI_VISION_ENABLED`.

No Telegram, mande a foto de um cupom com a legenda "@nubank", confirme, toque em 📎 Comprovante
e veja o `/uso`.

## Configuração
| Variável | Exemplo | Obrigatória |
|---|---|---|
| `AI_VISION_ENABLED` | `true` | não (padrão `true`) |
| `OPENAI_VISION_MODEL` | um modelo com entrada de imagem | não: sem ela usa o `OPENAI_MODEL` |
| `OPENAI_VISION_PRICE_INPUT_PER_1M` | `0.15` | sim, se houver o modelo de visão |
| `OPENAI_VISION_PRICE_OUTPUT_PER_1M` | `0.60` | sim, se houver o modelo de visão |

## Impactos e limitações
- **Migration:** nenhuma nova nesta branch; a `00006` veio em `feat/f5-arquivos`.
- **Rollback para 0.5.0:** é seguro. A tabela `attachments` fica sem uso.
- **Backup:** as fotos ficam no banco (ADR 0012), então o backup cresce. Um cupom tem de 100 KB a
  1 MB.
- **`OPENAI_MODEL` sem imagem:** se o modelo não aceitar imagem e não houver
  `OPENAI_VISION_MODEL`, a OpenAI recusa. O bot responde "Não consegui falar com a IA agora".
- **Um lançamento por foto:** um álbum vira um lançamento por foto. Um cupom com vários itens
  vira um lançamento só, pelo total.
- **Teste real:** a leitura na API real (qualidade, custo por imagem) ainda não foi conferida.
  Isso fica para o uso na VPS com o dono.
