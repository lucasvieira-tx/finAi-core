# 0034 — Observabilidade: `/status`, aviso de erro, batimento externo e `/healthz` com o agendador

- **Fase:** 8
- **Versão:** 1.0.0 (em andamento)
- **Branch:** `feat/f8-observabilidade`
- **Data:** 2026-12-21
- **ADRs relacionadas:** 0015, 0016 (§2)

## O que mudou
- **`/status`:** versão e tempo no ar; banco (ok e tamanho); último backup (data, tamanho, cópia
  externa, último ensaio e os mesmos problemas do `backup_check`); última volta do agendador e a
  última execução de cada job (`job_runs`); IA no mês (custo e teto); erros nas últimas 24h.
- **Aviso de erro no Telegram:** todo registro de nível ERROR do log vira
  "🚨 Erro: <mensagem> (<componente>)" para o dono. No máximo **1 por hora por mensagem** e
  **20 por dia**; o 20º diz que é o último. O resto só é contado (aparece no `/status`).
  `ERROR_ALERTS_ENABLED=false` desliga o aviso (a contagem continua).
- **Batimento externo (opcional):** com `HEARTBEAT_URL`, um GET a cada 5 minutos enquanto banco,
  agendador e Telegram respondem. Quando o bot cai, é o serviço externo (ex.: healthchecks.io)
  que avisa. Guia em `deploy/README.md` §8.
- **`/healthz`** agora tem `"scheduler"`: falha se o agendador passar mais de 3 minutos sem dar
  uma volta (com `SCHEDULER_ENABLED=false`, não aparece).

## Por quê
PRD RNF-05 (saber quando algo quebra) e o risco "o bot cai e ninguém percebe". ADR 0016 §2.

## Como funciona
- **`logger.Alerter`** embrulha o handler JSON (`Alerter.Wrap(logger.NewHandler(...))`, no
  `main.go`). Ele só olha a **mensagem** do registro e os atributos `job`, `route`, `check` e
  `purpose` (valores fixos do código, até 60 caracteres), vindos do próprio registro ou de
  `log.With`. Nenhum outro atributo (erro, período, valores) vai para o Telegram; o log em si
  continua completo. A contagem por hora fica em 24 posições (memória fixa).
- O envio é assíncrono: uma fila de 32 avisos consumida por `Alerter.Run`, que chama
  `Dispatcher.Notify`. Fila cheia descarta o aviso (o erro já foi contado). Falha no envio vai
  para o log como Warn, sem o erro bruto (pode ter a URL com o token), e não gera outro aviso.
- **`httpserver.Heartbeat`** roda junto com o resto (`runAll`). As verificações são as do
  `/healthz` mais o `getMe` do Telegram (`telegram.Bot.Check`), que não entra no `/healthz` para
  um Telegram fora do ar não marcar o container como doente. A URL nunca vai para o log: as
  falhas registram só "falha ao enviar" ou o código HTTP. A config valida a URL sem repeti-la
  na mensagem de erro.
- **`scheduler.Scheduler`** guarda a hora da última volta (`LastTick`) e implementa
  `HealthChecker` (`StaleAfter` = 3 × `Interval`).
- **Queries novas** (`queries/jobs.sql`): `LastJobRuns` (última `ran_at` por job) e
  `DatabaseSize` (`pg_database_size`). Sem migration.

| Arquivo | Papel |
|---|---|
| `internal/logger/alert.go` | `Alerter`: contagem, limites e texto do aviso |
| `internal/httpserver/heartbeat.go` | batimento externo |
| `internal/scheduler/scheduler.go` | `LastTick`, `Name`/`Check` |
| `internal/transport/telegram/status.go` | `/status` (`telegram.Status`, `RegisterStatus`) |
| `internal/transport/telegram/bot.go` | `Bot.Check` (getMe) |
| `internal/store/postgres/queries/jobs.sql` | `LastJobRuns`, `DatabaseSize` |
| `internal/config/config.go`, `cmd/finai/main.go` | variáveis novas e montagem |

## Como testar
```bash
make test
```
O que os testes cobrem: o aviso não leva atributos (nem valores no erro) e escapa HTML; o limite
por hora e por dia; desligado só conta; falha no envio não vaza o erro; o batimento não envia
com verificação falhando, trata 404 e servidor fora como falha e nunca loga a URL; o agendador
parado há mais de 3 minutos falha no `Check`; o texto do `/status` com tudo certo e com tudo
errado (sem erro bruto); as queries novas no PostgreSQL; a validação de `HEARTBEAT_URL`.

No bot: mande `/status`. Para ver um aviso de erro, pare o banco
(`docker compose stop db`) e mande `/saldo`; depois `docker compose start db`.

## Configuração
| Variável | Padrão | Para quê |
|---|---|---|
| `ERROR_ALERTS_ENABLED` | `true` | aviso de erro no Telegram |
| `HEARTBEAT_URL` | vazio | GET a cada 5 min quando saudável (segredo; vazio = desligado) |

## Impactos e limitações
- A contagem de erros fica em memória: um reinício zera o "erros nas últimas 24h".
- Um erro que acontece antes do bot conectar (ex.: banco fora na subida) não é avisado: o app nem
  sobe. É o caso que o batimento externo cobre.
- Uma rajada de erros diferentes gasta os 20 avisos do dia; os seguintes só aparecem no
  `/status` e no log.
- **Rollback para 0.8.0:** seguro; nada novo no banco.
