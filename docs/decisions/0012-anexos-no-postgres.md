# 0012 — Comprovantes guardados no PostgreSQL

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
O PRD RF-03 pede que a imagem do comprovante "fique guardada e vinculada à transação" e possa
ser vista depois. O PRD já previa uma tabela `attachments`, mas sem dizer onde ficam os bytes.
Há três lugares possíveis: o próprio Telegram (pelo `file_id`), uma pasta na VPS ou o banco.

Volume esperado para um usuário: de 50 a 100 comprovantes por mês, de 100 a 400 KB cada (a
versão até 1600 px), ou seja, de **60 a 500 MB por ano**.

## Decisão

**1. Tabela nova `attachments`** (migration nova):

```
attachments (id, transaction_id → transactions, kind['receipt'], mime, size_bytes,
             sha256, telegram_file_id, telegram_file_unique_id, data BYTEA, created_at,
             deleted_at)
```

- **`data`:** os bytes da imagem, guardados **no PostgreSQL**. Assim, o backup diário do banco
  (Fase 8, `pg_dump`) já leva os comprovantes junto, sem uma segunda coisa para guardar e
  restaurar.
- **`telegram_file_id`:** usado para **mostrar** o comprovante, porque o Telegram reenvia o
  arquivo por esse id sem upload. Se o id falhar (bot recriado, por exemplo), o bot envia os
  bytes guardados.
- **`sha256`:** reforça a detecção de comprovante repetido da ADR 0011 §7. A mesma imagem
  enviada de novo é avisada com certeza.

**2. Ciclo de vida.**
- O anexo nasce com o lançamento pendente.
- ❌ Cancelar ou ↩️ Desfazer marcam o anexo como excluído, junto com o lançamento.
- Uma limpeza **apaga os bytes** de anexos excluídos há mais de 30 dias.
- Só imagem de comprovante é guardada. Áudio não (ADR 0011 §1).

**3. Ver depois.** O lançamento que tem comprovante mostra o botão **📎 Comprovante** (no cartão
e no menu ✏️ Editar), e o extrato marca a linha com 📎.

## Alternativas consideradas
- **Só o `file_id` do Telegram:** custo zero de disco, mas o arquivo fica dependente do bot e
  do Telegram. Se o bot for recriado ou o Telegram apagar o arquivo, o comprovante se perde.
  Rejeitado como única cópia; fica como atalho para reenviar.
- **Pasta na VPS (volume Docker) com o caminho no banco:** banco menor, mas são duas coisas
  para fazer backup e manter em sincronia, e o restore fica mais frágil. Rejeitado. Se o volume
  crescer muito (vários GB), migrar para pasta ou armazenamento de objetos é uma mudança local
  (ADR nova).
- **Armazenamento de objetos (S3 ou R2):** robusto, mas é mais uma conta, mais credenciais e
  mais custo para um projeto de um usuário. Rejeitado por enquanto.

## Consequências
- O banco cresce de 60 a 500 MB por ano; o `pg_dump` fica proporcionalmente maior
- Um só backup cobre tudo; restaurar o banco restaura os comprovantes
- Ler as listas de lançamentos nunca carrega `data`; só o 📎 lê os bytes
