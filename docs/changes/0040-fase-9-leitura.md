# 0040 — Fase 9: leitura do PDF e máscaras

- **Fase:** 9
- **Versão:** 1.1.0 (não lançada)
- **Branch:** `claude/gallant-fermi-a6b7dt` (escopo de `feat/f9-leitura`)
- **Data:** 2026-12-22
- **ADRs relacionadas:** 0017 §2 e §3

## O que mudou
Novo pacote `internal/statement`. Ele lê o texto de um extrato em PDF, guarda só as linhas de
movimento e mascara os dados pessoais de cada uma. Também devolve o texto exato que irá para a IA
e um resumo do que foi mascarado. Ainda não está ligado ao bot nem à IA: isso entra em
`feat/f9-importacao`.

## Por quê
ADR 0017: o mínimo de dado pessoal deve sair do bot. O cabeçalho do extrato não sai, e o que sai
vai mascarado e pode ser conferido antes do envio.

## Como funciona
- **Leitura:** `Read(pdf, Options{OwnerNames, MaxPages, MaxLines})`.
  - O texto sai por `ledongthuc/pdf` (`Page.Content()`, com `recover`, porque a biblioteca entra
    em pânico com arquivos malformados).
  - As linhas são montadas pela posição na página (`rows.go`). O `GetTextByRow` da biblioteca
    ignora parte das posições, e a largura do texto costuma vir 0. Por isso um trecho termina
    quando a origem do caractere muda, ou quando a largura existe e não encosta no anterior.
- **Filtro:** `IsMovement` guarda só as linhas com data (`05/11`, `05 NOV 2026`,
  `5 de novembro`) ou valor (`1.234,56`). O cabeçalho e o rodapé ficam no bot.
- **Máscaras:** `Redactor.Redact` mascara e-mail, chave Pix aleatória, CNPJ, CPF (inclusive
  `***.456.789-**`), cartão (`**** 1234`, `final 1234`, número inteiro), telefone (inclusive
  0800), agência e conta, e seus nomes (`[você]`; a comparação ignora acento, maiúsculas e espaços
  repetidos).
  - Depois de Pix/TED/DOC/transferência, o nome da pessoa vira `[pessoa]`, menos quando parece
    empresa (lista de palavras como LTDA, PADARIA, IFOOD) ou a linha tem CNPJ.
  - Por fim, mascara dígitos longos (11 viram `[cpf]`, 14 `[cnpj]`, 15/16/19 `[cartão]`, o resto
    `[n]`).
  - Nenhuma máscara toca na parte inteira de um valor (`Conta 123,45`, `1234567,89`).
- **Saída:** `Statement.Prompt()` devolve `L<n>: <linha mascarada>` (o que o 👁️ vai mostrar), e
  `Masked.Describe()` devolve "seu nome (3×), CPF (1×), …".
- **Erros:** `ErrNotPDF`, `ErrEncrypted` (senha para abrir), `ErrUnreadable`, `ErrTooManyPages`
  (50), `ErrTooManyLines` (3000), `ErrNoText` (escaneado) e `ErrNoMovements`. Um PDF com só a
  senha do dono (abre sem senha) é lido normalmente.

## Como testar
`go test ./internal/statement`. Os testes geram extratos falsos com o `fpdf`: tabela com data por
linha, e agrupado por dia em duas páginas, com cabeçalho (nome, CPF, endereço, agência e conta) e
rodapé. Eles conferem o prompt exato e que nada do cabeçalho sai. Há também os casos de erro, a
montagem de linhas com larguras e fora de ordem, e os *fuzz* `FuzzRedact` e `FuzzRead`:
```bash
go test ./internal/statement -run '^$' -fuzz FuzzRead -fuzztime 30s
```

## Configuração
Nenhuma ainda. `IMPORT_OWNER_NAMES` entra com a importação.

## Impactos e limitações
- Biblioteca nova `github.com/ledongthuc/pdf` (BSD-3), fixada num commit, porque o projeto não
  publica tags.
- O mascaramento é por padrões. Um layout novo pode deixar passar algo; por isso o 👁️ existe, e
  cada caso vira teste.
- Um Pix para uma loja com nome de pessoa ("PIX ENVIADO JOSE CARLOS") vira `[pessoa]` e cai em
  Outros: a privacidade vem antes da categoria. Você corrige na revisão, e a regra aprendida usa
  a descrição original.
- Só o PDF gerado pelo `fpdf` foi testado. A primeira leitura de um extrato real será na sua VPS.
