# 0007 — Deploy: imagem publicada no GHCR e compose de produção na VPS

- **Status:** Aceita
- **Data:** 2026-12-21
- **Aprovado por:** João Lucas (2026-12-21)

## Contexto
O app precisa rodar na VPS com Docker Compose (RNF-06). A imagem precisa ser construída em
algum lugar.

## Decisão
- Ao criar uma tag `vX.Y.Z`, o CI constrói a imagem e publica no **GitHub Container Registry**
  (`ghcr.io/lucasvieira-tx/finai-core:X.Y.Z` e `:latest`), com a permissão `packages: write`
  só nesse job.
- Na VPS, `deploy/docker-compose.prod.yml` baixa a imagem pela versão fixada no `.env`
  (`FINAI_VERSION=0.3.0`). Atualizar = trocar a versão + `docker compose pull && up -d`.
  Rollback = voltar a versão anterior.
- A VPS faz login no GHCR com um token pessoal do GitHub de **só leitura**
  (`read:packages`), criado por você e guardado só na VPS.
- Guia passo a passo em `deploy/README.md`: preparar a VPS, criar o bot no @BotFather,
  configurar o `.env`, subir, atualizar, ver logs e fazer rollback.

## Alternativas consideradas
- **Build na própria VPS** (`git pull && docker compose build`): sem registry e sem token, mas
  compila Go na VPS (CPU e RAM), as versões não ficam imutáveis e o rollback é mais lento.
  Continua documentado como plano B.

## Consequências
- Deploy reproduzível e versionado pelas tags
- Exige criar um token de leitura do GHCR na VPS (passo único)

## Nota de implementação (2026-12-21)
O repositório é **público**, então a imagem no GHCR pode ser pública e a VPS baixa sem token. O
token `read:packages` virou opcional, para quem preferir a imagem privada (ver `deploy/README.md`
§4). A imagem é publicada para **amd64 e arm64**, cobrindo VPS x86 e ARM.
