# 0036 — Revisão de segurança e endurecimento

- **Fase:** 8
- **Versão:** 1.0.0 (em andamento)
- **Branch:** `chore/f8-seguranca`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0007, 0016 (§4)

## O que mudou
- **`docs/SECURITY.md`:** modelo de ameaça, o que foi revisado em cada área (quem é atendido, SQL,
  HTML, botões, arquivos, logs, IA, abuso, segredos, contêineres, backup, dependências) e como
  trocar cada segredo.
- **Corrigido na revisão:**
  - o bot **ignora o dono num grupo** (`Request.Group`): antes, se o bot fosse colocado num grupo,
    as respostas com dados financeiros iriam para o grupo;
  - o **aviso de botão** é cortado em 200 caracteres (`toastText`): com uma descrição longa, o
    "Vou lembrar disso para …" passava do limite, o Telegram recusava e o dono via "Algo deu
    errado";
  - os **dumps na VPS** passam de `644` para `600` (`umask 077` no script); `status.json` e
    `restore.json` continuam `644` para o app ler;
  - `golang.org/x/image` de v0.30.0 para v0.49.0: o primeiro `govulncheck` no CI achou
    GO-2026-4962 (memória excessiva ao ler uma fonte SFNT, alcançável pelos gráficos) e
    GO-2026-4815 (TIFF). As fontes são as embutidas do `gonum/plot`, não do usuário, mas a
    correção é só uma versão menor.
- **Compose de produção:**
  - app: `read_only`, `tmpfs: /tmp`, `cap_drop: [ALL]`, `no-new-privileges`;
  - db: `cap_drop: [ALL]` + só `CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `SETGID`, `SETUID` (o entrypoint
    do postgres ajusta o dono da pasta e troca de usuário), `no-new-privileges`;
  - backup: `read_only`, `tmpfs: /tmp, /root`, `cap_drop: [ALL]` + `DAC_OVERRIDE`,
    `no-new-privileges`.
- **CI:** job "Vulnerabilidades (govulncheck)" em todo PR.
- **Dependabot** (`.github/dependabot.yml`): semanal (segunda) para módulos Go (menores e
  correções agrupados), GitHub Actions, Dockerfiles e compose. PostgreSQL de versão maior fica de
  fora.

## Por quê
ADR 0016 §4: antes da 1.0.0, revisar o que já existe e reduzir o que um problema consegue fazer.

## Como funciona
- `Request.Group` vem do tipo do chat (`private` ou não) na mensagem e na mensagem do botão. O
  `Dispatch` ignora antes de marcar o update, sem responder (responder no grupo seria o vazamento).
- O `DAC_OVERRIDE` do backup foi conferido: sem ele, o container não grava numa `~/finai/backups`
  criada pelo usuário da VPS (dono uid 1000).

| Arquivo | Papel |
|---|---|
| `docs/SECURITY.md` | a revisão e a troca de segredos |
| `deploy/docker-compose.prod.yml` | endurecimento dos três serviços |
| `deploy/backup/finai-backup` | `umask 077`, status `644` |
| `internal/transport/telegram/request.go`, `dispatcher.go` | `Group` e o filtro |
| `internal/transport/telegram/client.go` | `toastText` |
| `.github/workflows/ci.yml`, `.github/dependabot.yml` | govulncheck e Dependabot |

## Como testar
```bash
make test
```
- **Go:** grupo ignorado (parse e dispatcher), aviso cortado em 200 caracteres.
- **Compose, nesta máquina com Docker:** o compose endurecido subiu o banco (healthy), o app
  aplicou as migrations com o sistema de arquivos só leitura (parou só no token falso do
  Telegram, como esperado), e o backup fez dump, cópia externa (`crypt` local) e ensaio gravando
  numa pasta do uid 1000; escrita fora de `/backups` foi recusada; o usuário do app (65532) lê
  o `status.json` e não lê o dump. `deploy/backup/test.sh` passou na imagem (com o rclone
  compilado localmente no lugar do `apk`, que não é acessível daqui; o CI monta a imagem real).
- **govulncheck:** não roda aqui (o `vuln.go.dev` não é acessível). No CI, falhou na primeira
  execução com as duas vulnerabilidades do `golang.org/x/image` acima, como devia, e passou
  depois da atualização.

## Impactos e limitações
- Copiar um dump da VPS para fora agora precisa de `sudo` (guia §7).
- Se alguém precisar escrever no disco do app no futuro, vai precisar de um `tmpfs` ou volume
  novo no compose.
- **Rollback para 0.8.0:** seguro; o compose endurecido também serve para a 0.8.0.
