# Roadmap

Cada fase tem **um ou mais branches de escopo**, termina com uma versão (SemVer) e só começa
depois que você aprova o plano dela. Legenda: ⬜ não iniciada · 🟨 em andamento · ✅ concluída · ⏸️ aguardando aprovação

| Fase | Status | Versão |
|---|---|---|
| 0 — Documentação e decisões | ✅ | v0.1.0 |
| 1 — Fundação | ✅ | v0.2.0 |
| 2 — Bot Telegram + deploy | ✅ (imagem publicada; deploy na VPS com o dono) | v0.3.0 |
| 3 — IA no texto | ✅ (imagem publicada; primeira chamada real na VPS com o dono) | v0.4.0 |
| 4 — Categorias, contas, edição | ✅ (imagem publicada; uso real na VPS com o dono) | v0.5.0 |
| 5 — Áudio e foto | ✅ (imagem publicada; uso real na VPS com o dono) | v0.6.0 |
| 6 — Consultas e relatórios | ✅ (imagem publicada; uso real na VPS com o dono) | v0.7.0 |
| 7 — Orçamentos e recorrências | ✅ (imagem publicada; uso real na VPS com o dono) | v0.8.0 |
| 8 — Robustez → v1.0.0 | 🟨 (código pronto; PRs, tag e uso real com o dono) | v1.0.0 |
| 9 — Importação de extratos em PDF | 🟨 (código pronto; PR, tag e uso real com o dono) | v1.1.0 |
| 10 — Painel financeiro local | 🟨 (código pronto; PR, tag e uso real com o dono) | v1.2.0 |

---

## Fase 0 — Documentação e decisões
**Objetivo:** ter o contexto completo do projeto escrito, para qualquer pessoa ou IA continuar.
- PRD, roadmap, arquitetura proposta, ADRs, fluxo de trabalho, CLAUDE.md/AGENTS.md
- ✅ ADRs 0002–0005 aprovadas em 2026-12-21

## Fase 1 — Fundação
**Objetivo:** projeto Go compilando, com banco, migrations e Docker, sem funcionalidade de negócio.
- Atualizar Go, estrutura de pastas (`cmd/`, `internal/`), config por env, logger estruturado
- PostgreSQL via Docker Compose, migrations, camada de repositório
- Health check, Makefile, lint, CI (GitHub Actions: build + test + lint)
- **Pronto quando:** `docker compose up` sobe o app + banco e as migrations rodam
- ✅ Plano aprovado em 2026-12-21. Branches: `chore/f1-estrutura-go` ✅ · `chore/f1-postgres-migrations` ✅ · `chore/f1-ci` ✅

## Fase 2 — Bot Telegram + deploy
**Objetivo:** primeiro uso real, ainda sem IA.
- ✅ Plano e ADRs 0006/0007 aprovados em 2026-12-21

| Branch | Entrega |
|---|---|
| `docs/f2-plano` ✅ | ADRs 0006/0007, este plano, ajustes no WORKFLOW (tags, PRs empilhados) |
| `feat/f2-telegram-bot` ✅ | Conexão com o bot (long polling), whitelist do `TELEGRAM_ALLOWED_USER_ID`, idempotência por `update_id`, `/start`, `/ajuda`, recuperação de pânico nos handlers |
| `feat/f2-comandos-lancamento` ✅ | `internal/domain/money` (parse/format BRL: `45`, `45,90`, `1.234,56`, `R$ 10`); `/gasto` e `/receita` com `#categoria` opcional; `/saldo`; `/extrato` (paginado com botões); `/desfazer`; `/categorias` (só leitura, adicionado) |
| `chore/f2-deploy-vps` ✅ | Publicação da imagem no GHCR ao criar tag; `deploy/docker-compose.prod.yml`; `deploy/README.md` (guia da VPS) |

**Exemplos de uso ao final da fase:**
```
/gasto 45,90 ifood #delivery   → 💸 R$ 45,90 · Delivery · Carteira · hoje
/receita 5000 salário #salario → 💰 R$ 5.000,00 · Salário
/saldo                         → Carteira: R$ 4.954,10
/extrato                       → últimos 10 lançamentos  [◀️] [▶️]
/desfazer                      → remove o último lançamento (com confirmação)
```
Sem `#categoria`, o lançamento vai para "Outros". A sugestão automática chega na Fase 3 com a IA.
Lançamentos por comando já entram **confirmados** (você digitou os dados; não há sugestão da IA).

**Pronto quando:** o bot responde no seu Telegram, rodando na VPS, e os lançamentos aparecem no
`/saldo` e no `/extrato`.

## Fase 3 — IA no texto
**Objetivo:** mandar "gastei 45,90 no ifood ontem" e confirmar com um toque.
- ✅ Plano e ADR 0008 aprovados em 2026-12-21
- ✅ `feat/f3-cliente-ia` ([0010](changes/0010-fase-3-cliente-ia.md))
- ✅ `feat/f3-texto-livre` ([0011](changes/0011-fase-3-texto-livre.md))

| Branch | Entrega |
|---|---|
| `docs/f3-plano` ✅ | ADR 0008 e este plano |
| `feat/f3-cliente-ia` ✅ | `internal/ai`: cliente OpenAI (structured outputs, timeout), tabela `ai_calls` com custo por chamada, teto mensal, `AI_ENABLED`, comando `/uso` |
| `feat/f3-texto-livre` ✅ | Extração de lançamento do texto livre; lançamento `pending` + cartão `[✅ Confirmar] [🏷️ Categoria] [❌ Cancelar]`; seletor de categoria por botões (categoria → subcategoria); tabela `category_rules` (aprende com as correções e vale também no `/gasto` sem tag); `VERSION` 0.4.0 |

**Como vai ficar:**
```
Você: gastei 45,90 no ifood ontem
Bot:  💸 R$ 45,90 · Delivery (Alimentação)
      ifood · Carteira · ontem
      [✅ Confirmar] [🏷️ Categoria] [❌ Cancelar]
Você: (toca em ✅)
Bot:  ✅ Despesa registrada …                         [↩️ Desfazer]

Você: recebi 1200 do freela do site
Bot:  💰 R$ 1.200,00 · Freelance …  [✅] [🏷️] [❌]

Você: /uso
Bot:  IA em dezembro: 37 chamadas · US$ 0,04 de US$ 5,00
```

**Fora desta fase (vai para as próximas):** perguntas ("quanto gastei com uber?") → Fase 6;
escolher a conta pelo texto ("no nubank") → Fase 4; áudio e foto → Fase 5. Se faltar o valor,
o bot pede para reenviar a mensagem com ele, sem conversa em várias etapas.

**Pronto quando:** texto livre vira um lançamento pendente com a categoria certa na maioria das
vezes, a confirmação e a correção funcionam por botões, e o custo aparece no `/uso`.

## Fase 4 — Categorias, contas e edição
**Objetivo:** organizar as próprias categorias e contas, usar cartão de crédito com fatura e
parcelas, e corrigir qualquer lançamento.
- ✅ Plano e ADRs 0009/0010 aprovados em 2026-12-21
- ✅ `feat/f4-respostas` ([0013](changes/0013-fase-4-respostas.md))
- ✅ `feat/f4-categorias` ([0014](changes/0014-fase-4-categorias.md))
- ✅ `feat/f4-contas` ([0015](changes/0015-fase-4-contas.md))
- ✅ `feat/f4-cartao` ([0016](changes/0016-fase-4-cartao.md))
- ✅ `feat/f4-edicao` ([0017](changes/0017-fase-4-edicao.md))

| Branch | Entrega |
|---|---|
| `docs/f4-plano` ✅ | ADRs 0009 e 0010, este plano, Fase 3 marcada como concluída |
| `feat/f4-respostas` ✅ | Tabela `pending_inputs` e roteamento de respostas à pergunta do bot (ADR 0009) |
| `feat/f4-categorias` ✅ | `/categorias` com botões: ➕ nova, ➕ subcategoria, ✏️ renomear, 🗄️ arquivar (com confirmação; "Outros" não sai). `/categoria nova Pets` em uma linha. Arquivada some das sugestões, do seletor e da IA; o histórico fica |
| `feat/f4-contas` ✅ | `/contas`: listar, criar (tipo por botão, nome por resposta, saldo inicial), cartão com fechamento/vencimento, definir padrão, arquivar. `@conta` no `/gasto`/`/receita`; conta pelo texto livre (IA recebe os nomes); botão 🏦 Conta no cartão pendente. `/transferir 500 nubank carteira`. `/saldo` com cartões separados |
| `feat/f4-cartao` ✅ | `/fatura [cartão]`: fatura aberta, próxima e vencimento. `/pagar [cartão]` (transferência com o valor da fatura fechada). Parcelamento: "tv 3000 em 10x no nubank" e `/gasto 3000 tv 10x @nubank` → cartão mostra "10x de R$ 300,00"; confirmar/cancelar/desfazer agem no grupo |
| `feat/f4-edicao` ✅ | Botões ✏️ Editar e 🗑️ Excluir no lançamento confirmado e em `/extrato` (escolha numerada). Editar: valor, descrição, data (por resposta), categoria e conta (por botões). Parcelas: "só esta ou esta e as próximas". `VERSION` 0.5.0 |

**Como vai ficar:**
```
Você: comprei uma tv de 3000 em 10x no nubank
Bot:  📝 Confirma este lançamento?
      💸 R$ 3.000,00 em 10x de R$ 300,00 · Compras
      tv · Nubank (cartão) · hoje · 1ª parcela na fatura de janeiro
      [✅ Confirmar] [🏷️ Categoria] [🏦 Conta] [❌ Cancelar]

Você: /fatura
Bot:  💳 Nubank — fatura aberta (fecha 05/01, vence 12/01): R$ 1.245,90
      Próxima (fecha 05/02): R$ 300,00 (parcelas)
      [Pagar fatura fechada]

Você: /extrato → ✏️ Editar → 3 → Valor
Bot:  ✏️ Novo valor para "uber":     (você responde: 23,50)
Bot:  ✅ Atualizado · R$ 23,50 · App de transporte (Transporte)
```

**Fora desta fase:** orçamentos e recorrências (Fase 7), relatórios (Fase 6), juros/anuidade
automáticos (lance à mão), importar extrato de banco.

**Pronto quando:** dá para criar e arquivar categorias e contas pelo bot, lançar no cartão
(inclusive parcelado), ver e pagar a fatura, transferir entre contas e editar ou excluir
qualquer lançamento, tudo com botões.

## Fase 5 — Áudio e foto
**Objetivo:** registrar um gasto mandando uma mensagem de voz ou a foto do comprovante, com o
mesmo cartão de confirmação do texto.
- ✅ Plano e ADRs 0011 (áudio e foto com a IA) e 0012 (comprovantes no PostgreSQL) aprovados em
  2026-12-21
- ✅ `feat/f5-arquivos` ([0019](changes/0019-fase-5-arquivos.md))
- ✅ `feat/f5-audio` ([0020](changes/0020-fase-5-audio.md))
- ✅ `feat/f5-foto` ([0021](changes/0021-fase-5-foto.md))

| Branch | Entrega |
|---|---|
| `docs/f5-plano` | ADRs 0011 e 0012, este plano, Fase 4 marcada como concluída |
| `feat/f5-arquivos` | O bot recebe voz, áudio, foto e imagem como arquivo (antes só texto): `Request` ganha o arquivo, o dispatcher ganha `HandleMedia`. Download pelo `getFile` com limite de tamanho e sem logar a URL. "digitando…" enquanto processa. Tabela `attachments` (migration `00006`) e o store dela |
| `feat/f5-audio` | `ai.Client.Transcribe` (custo por minuto em `ai_calls`, teto mensal, finalidade `transcribe`). Voz → transcrição → `FreeText.Interpret` com `source = audio`. O cartão mostra `🎙️ "…"`. Voz acima de 2 min recusada sem chamar a IA. Novas variáveis `OPENAI_TRANSCRIBE_MODEL` e `OPENAI_PRICE_TRANSCRIBE_PER_MIN` |
| `feat/f5-foto` | Imagem no `ai.Client.Structured`; `FreeText.InterpretReceipt` (estabelecimento, valor, data até 1 ano, conta, parcelas; legenda como dica). Foto guardada em `attachments` e ligada ao lançamento. Botão 📎 Comprovante (cartão, ✏️ Editar, 📎 no extrato). Aviso de comprovante repetido (mesmo valor, data e descrição parecida, ou mesmo `sha256`). `/uso` por finalidade. `OPENAI_VISION_MODEL`, `AI_VISION_ENABLED`. Limpeza dos bytes de anexos excluídos há mais de 30 dias. `VERSION` 0.6.0 |

**Como vai ficar:**
```
Você: 🎙️ (voz, 4 s) "gastei quarenta e cinco no mercado ontem no nubank"
Bot:  🎙️ "gastei 45 no mercado ontem no nubank"
      📝 Confirma este lançamento?
      💸 R$ 45,00 · Mercado (Alimentação)
      mercado · Nubank · ontem
      💳 Cai na fatura que fecha 05/01
      [✅ Confirmar] [🏷️ Categoria] [🏦 Conta] [❌ Cancelar]

Você: 📷 (foto do cupom) legenda: "no inter"
Bot:  🧾 Li o comprovante
      📝 Confirma este lançamento?
      💸 R$ 87,40 · Mercado (Alimentação)
      Supermercado Bom Preço · Inter · 19/12
      [✅ Confirmar] [🏷️ Categoria] [🏦 Conta] [❌ Cancelar]

Você: (a mesma foto de novo)
Bot:  ⚠️ Parece repetido: R$ 87,40 em 19/12 · Supermercado Bom Preço
      📝 Confirma este lançamento? …

Você: /extrato → 📎 na linha → ✏️ Editar → 📎 Comprovante
Bot:  (reenvia a foto)
```

**Fora desta fase:** PDF (comprovante de PIX e boleto), várias compras num cupom só, nota
fiscal pela chave/QR code e transferências por voz ou foto.

**Pronto quando:** voz e foto viram lançamento pendente com o cartão de sempre, o custo aparece
no `/uso` separado por finalidade, o comprovante pode ser visto depois e nada de áudio, imagem
ou transcrição aparece nos logs.

## Fase 6 — Consultas e relatórios
**Objetivo:** saber para onde o dinheiro foi, por comando ou perguntando, e levar os dados para
fora (relatório com gráficos, CSV e PDF).
- ✅ Plano e ADRs 0013 (consultas, perguntas e relatórios) e 0014 (gráficos e PDF) aprovados em
  2026-12-21
- ✅ `feat/f6-consultas` ([0023](changes/0023-fase-6-consultas.md))
- ✅ `feat/f6-perguntas` ([0024](changes/0024-fase-6-perguntas.md))
- ✅ `feat/f6-relatorio` ([0025](changes/0025-fase-6-relatorio.md))
- ✅ `feat/f6-exportar` ([0026](changes/0026-fase-6-exportar.md))

| Branch | Entrega |
|---|---|
| `docs/f6-plano` | ADRs 0013 e 0014, este plano, Fase 5 marcada como concluída |
| `feat/f6-consultas` | `app.ParsePeriod` (`hoje`, `semana`, `mês passado`, `dezembro`, `30d`, `01/12 a 15/12`…), `app.Filter` e as consultas agregadas (total, por categoria com a raiz, por mês, maiores lançamentos). `/gastos` e `/receitas` com total, top 5 categorias e comparação com o período anterior. `/extrato` com período e filtros (`#categoria`, `@conta`, texto) |
| `feat/f6-perguntas` | `intent` e `query` no schema do texto livre: "quanto gastei com uber esse mês?" vira um `app.Filter` validado e a resposta é montada pelo código (a IA não vê os números). Vale para voz. O cabeçalho mostra o que foi entendido |
| `feat/f6-relatorio` | `gonum/plot` (ADR 0014), pacote `internal/report`. `/relatorio [mês]`: resumo vs. mês anterior, gráfico de despesas por categoria e de receitas × despesas em 6 meses, insights da IA a partir só de agregados (finalidade `insights` no `/uso`) |
| `feat/f6-exportar` | `/exportar [período] [csv\|pdf]`: CSV para o Excel brasileiro (`;`, vírgula decimal, BOM, proteção contra fórmulas) e PDF com resumo, gráficos e tabela (até 2.000 linhas). `Client.SendDocument`. `VERSION` 0.7.0 |

**Como vai ficar:**
```
Você: /gastos mês passado
Bot:  💸 Gastos em novembro: R$ 4.210,30 (87 lançamentos) ▲ 8% vs. outubro
      1. Alimentação  R$ 1.520,00  36%
      2. Moradia      R$ 1.200,00  29%
      3. Transporte   R$   610,40  14% …
      [📋 Lançamentos] [📊 Relatório]

Você: quanto gastei com uber esse mês?
Bot:  🔎 Gastos · texto “uber” · 01/12 a 21/12
      R$ 312,40 em 14 lançamentos
      [📋 Lançamentos]

Você: /relatorio
Bot:  📊 Dezembro (até dia 21): receitas R$ 6.000,00 · despesas R$ 3.950,10 · saldo R$ 2.049,90
      (imagem: despesas por categoria) (imagem: últimos 6 meses)
      💡 Delivery subiu 40% em relação à média dos últimos 3 meses.
      💡 Transporte caiu pela metade desde outubro. …

Você: /exportar 2026 pdf
Bot:  (documento finai-2026.pdf)
```

**Fora desta fase:**
- os resumos automáticos semanal e mensal, que vão para a Fase 7, junto com o agendador das
  recorrências;
- a exportação em XLSX;
- os gráficos de pizza (veja a ADR 0013 §5);
- perguntas que comparam dois períodos ("gastei mais em novembro ou dezembro?"): o `/gastos` já
  mostra a comparação com o período anterior.

**Pronto quando:**
- o `/gastos`, o `/extrato` com filtros, uma pergunta por texto ou voz, o `/relatorio` e o
  `/exportar` funcionam no Telegram;
- a IA nunca recebe lançamentos individuais nem devolve números que chegam ao usuário;
- os logs não mostram valores nem descrições.

## Fase 7 — Orçamentos e recorrências
**Objetivo:** o bot passa a falar sozinho na hora certa: avisa quando um orçamento aperta,
lembra das contas fixas no dia e manda o resumo da semana e do mês.
- ✅ Plano e ADR 0015 (orçamentos, recorrências e agendador) aprovados em 2026-12-21
- ✅ `feat/f7-agendador` ([0028](changes/0028-fase-7-agendador.md))
- ✅ `feat/f7-orcamentos` ([0029](changes/0029-fase-7-orcamentos.md))
- ✅ `feat/f7-recorrencias` ([0030](changes/0030-fase-7-recorrencias.md))
- ✅ `feat/f7-resumos` ([0031](changes/0031-fase-7-resumos.md))

| Branch | Entrega |
|---|---|
| `docs/f7-plano` | ADR 0015 (Proposta), este plano, Fase 6 marcada como concluída |
| `feat/f7-agendador` | Pacote `internal/scheduler` (ticker de 1 min, relógio injetável) e tabela `job_runs` (migration `00007`) para rodar cada job uma vez por período e recuperar o que ficou para trás. Envio de mensagens sem pergunta para o dono. A limpeza de comprovantes vira um job. `SCHEDULER_ENABLED` |
| `feat/f7-orcamentos` | `budgets` e `budget_alerts` (migration `00008`). `/orcamento #categoria valor` (0 remove), `/orcamentos [mês]` com barra, %, quanto resta e ritmo. Alertas de 80% e 100% junto com a confirmação do lançamento, uma vez por nível por mês |
| `feat/f7-recorrencias` | `recurrences` e `transactions.recurrence_id` (migration `00009`). `/recorrente [receita] valor descrição [#cat] [@conta] [quando]`, `/recorrentes` com ⏸️/▶️/🗑️. Job que cria o lançamento **pendente** no dia (`RECURRING_AT`) e manda o cartão "Foi pago?", sem duplicar e recuperando até 3 ocorrências perdidas |
| `feat/f7-resumos` | Resumo semanal (domingo, `WEEKLY_SUMMARY_AT`, sem IA) e mensal (dia 1, `MONTHLY_SUMMARY_AT`, o `/relatorio` do mês anterior + fechamento dos orçamentos). Variáveis para desligar. `VERSION` 0.8.0 |

**Como vai ficar:**
```
Você: /orcamento #alimentacao 1500
Bot:  🎯 Orçamento de Alimentação: R$ 1.500,00 por mês. Neste mês: R$ 930,00 (62%).

Você: /gasto 320 mercado #mercado
Bot:  ✅ Despesa · R$ 320,00 · Mercado (Alimentação) …
      ⚠️ Alimentação chegou a 83% do orçamento: R$ 1.250,00 de R$ 1.500,00 (restam R$ 250,00).

Você: /orcamentos
Bot:  🎯 Orçamentos · dezembro
      Alimentação  ▓▓▓▓▓▓▓▓░░ 83%  R$ 1.250 de R$ 1.500 · restam R$ 250
      Transporte   ▓▓▓░░░░░░░ 31%  R$ 155 de R$ 500 · restam R$ 345
      No ritmo atual, Alimentação fecha o mês em R$ 1.840.

Você: /recorrente 1800 aluguel #moradia todo dia 5
Bot:  🔁 Aluguel · R$ 1.800,00 · Moradia · todo dia 5. Próximo: 05/01.

(dia 5, 08:00)
Bot:  🔁 Aluguel · R$ 1.800,00 · Moradia · vence hoje. Foi pago?
      [✅ Confirmar] [🏷️ Categoria] [❌ Não desta vez]

(domingo, 20:00)
Bot:  🗓️ Semana 15/12 a 21/12: despesas R$ 812,40 ▼ 12% · receitas R$ 0,00
      1. Alimentação R$ 410,00 · 2. Transporte R$ 150,00 · 3. Lazer R$ 98,00
      🎯 Alimentação em 83% · ⏳ 2 pendentes · 🔁 próximos 7 dias: Netflix (27/12)
```

**Fora desta fase:**
- recorrência por texto livre com a IA ("todo mês pago 1.800 de aluguel");
- transferências e parcelamentos recorrentes;
- orçamento com valor diferente a cada mês, orçamento total ou de receita;
- ligar e desligar os resumos pelo chat (nesta fase, pelo `.env`);
- backup automático (Fase 8).

**Pronto quando:**
- um orçamento avisa em 80% e 100% uma vez só no mês;
- uma recorrência gera um único pendente por ocorrência, mesmo com reinício no meio;
- os resumos chegam no horário e não se repetem depois de um reinício;
- nada novo é gravado como confirmado sem o toque do dono.

## Fase 8 — Robustez (v1.0.0)
**Objetivo:** dá para confiar os dados ao bot. Eles existem fora da VPS, criptografados; o dono
fica sabendo quando algo quebra (inclusive quando o bot cai); um loop não queima a IA; e qualquer
pessoa (ou IA) consegue operar, atualizar e restaurar seguindo um guia só.
- ✅ Plano e ADR 0016 (backup, observabilidade e limites) aprovados em 2026-12-21
- ✅ `feat/f8-backup` ([0033](changes/0033-fase-8-backup.md))
- ✅ `feat/f8-observabilidade` ([0034](changes/0034-fase-8-observabilidade.md))
- ✅ `feat/f8-limites` ([0035](changes/0035-fase-8-limites.md))
- ✅ `chore/f8-seguranca` ([0036](changes/0036-fase-8-seguranca.md))
- ✅ `docs/f8-operacao` ([0037](changes/0037-fase-8-operacao.md))

| Branch | Entrega |
|---|---|
| `docs/f8-plano` | ADR 0016 (Proposta), este plano, Fase 7 marcada como concluída |
| `feat/f8-backup` | Imagem `finai-backup` (`deploy/backup/`: `postgres:17-alpine` + `rclone` + `backup.sh`) publicada pelo Release. Dump diário às `BACKUP_AT`, conferido com `pg_restore --list`, 30 dias locais, cópia externa criptografada (rclone `crypt`; 30 diários + 12 mensais), `status.json`, ensaio de restauração mensal num banco temporário, `restore.sh`. No app: `/backups` só leitura e job `backup_check` que avisa se o backup atrasou ou falhou |
| `feat/f8-observabilidade` | `/status` (versão, uptime, banco, backup, jobs, IA no mês, erros em 24h). Alerta de erro no Telegram (só a mensagem do log, 1 por hora por mensagem, até 20 por dia). `HEARTBEAT_URL` opcional (GET a cada 5 min). `/healthz` com o agendador |
| `feat/f8-limites` | `RATE_LIMIT_MESSAGES` (30/min) e `RATE_LIMIT_AI` (20/min) em memória; `ai.ErrRateLimited` tratado como IA indisponível |
| `chore/f8-seguranca` | `govulncheck` no CI, Dependabot (Go, Actions, Docker), compose com `read_only`, `no-new-privileges` e `cap_drop`. Revisão de ponta a ponta com as correções e `docs/SECURITY.md` (modelo de ameaça, o que foi revisado, como trocar cada segredo) |
| `docs/f8-operacao` | `docs/OPERATIONS.md`: instalar, atualizar, voltar versão, backup e restauração, configurar o destino externo (R2, B2 ou Google Drive), o que cada alerta quer dizer e o que fazer, problemas comuns. README, ARCHITECTURE e `deploy/README.md` revistos. `VERSION` 1.0.0 |

**Como vai ficar:**
```
(todo dia, 03:30, sem mensagem se der tudo certo)

(se algo falhar, 07:00)
Bot:  ⚠️ Backup: a cópia externa de hoje falhou (o backup local está ok, 12,4 MB).
      Veja /status e o guia de operação, seção "Backup".

Você: /status
Bot:  🩺 finAi 1.0.0 · no ar há 6 dias
      🗄️ Banco ok · 48 MB
      💾 Último backup: hoje 03:30 · 12,4 MB · cópia externa ⚠️ falhou · ensaio 02/12 ✅
      ⏱️ Jobs: recorrências hoje 08:00 · resumo semanal 20/12 20:00 · resumo mensal 01/12 09:00
      🤖 IA em dezembro: US$ 0,84 de US$ 5,00
      🚨 Erros nas últimas 24h: 1

(um erro no meio da noite)
Bot:  🚨 Erro: falha ao enviar o resumo semanal (scheduler). Mais detalhes no log.
```

**Fora desta fase:**
- painel web, métricas Prometheus ou logs num serviço externo;
- backup contínuo (WAL/PITR): o diário cobre o uso de uma pessoa;
- múltiplos usuários ou contas compartilhadas;
- desligar alertas pelo chat (nesta fase, pelo `.env`).

**Pronto quando:**
- o backup roda sozinho, chega criptografado no destino externo e o ensaio de restauração passa;
- a restauração a partir do destino externo, numa VPS limpa, segue o guia sem passos faltando;
- um erro em produção vira um aviso no Telegram sem dado financeiro, e o bot fora do ar é avisado
  pelo batimento externo;
- o CI barra dependência com vulnerabilidade conhecida;
- `docs/OPERATIONS.md` responde "como eu…" para instalar, atualizar, voltar versão e restaurar;
- a v1.0.0 está publicada.

## Fase 9 — Importação de extratos em PDF (v1.1.0)
**Objetivo:** você manda os PDFs de extrato dos últimos meses, de cada conta e da fatura do
cartão, e o bot monta o histórico inicial. Ele lê o texto no próprio bot, mascara os dados
pessoais antes da IA, categoriza, junta as transferências entre as suas contas e ajusta o saldo,
tudo numa importação pendente que você revisa e confirma de uma vez. Decisões na
[ADR 0017](decisions/0017-importacao-de-extratos-pdf.md).
- ✅ Plano e ADR 0017 aprovados em 2026-12-22 ([0039](changes/0039-fase-9-plano.md))
- ✅ `feat/f9-leitura` ([0040](changes/0040-fase-9-leitura.md))
- ✅ `feat/f9-importacao` ([0041](changes/0041-fase-9-importacao.md))
- ✅ `feat/f9-revisao` ([0042](changes/0042-fase-9-revisao.md))
- ✅ `feat/f9-contas` ([0043](changes/0043-fase-9-contas.md))
- ✅ `docs/f9-guia` ([0044](changes/0044-fase-9-guia.md)) — falta: merge do PR, tag `v1.1.0` e o primeiro extrato real

| Branch | Entrega |
|---|---|
| `docs/f9-plano` | ADR 0017 (Proposta) e este plano |
| `feat/f9-leitura` | `internal/statement`: texto do PDF em linhas (`ledongthuc/pdf`), filtro de linhas de movimento, máscaras (CPF, CNPJ, cartão, agência/conta, e-mail, telefone, chave Pix, `[você]` por `IMPORT_OWNER_NAMES`, `[pessoa]` depois de Pix/TED) com o relatório do que foi mascarado. Extratos falsos gerados com `fpdf` nos testes. Sem bot e sem IA ainda |
| `feat/f9-importacao` | Migration (`imports`, `transactions.import_id`/`import_line_hash`, `source = 'import'`). `app.Import`: chamadas de até 150 linhas (finalidade `import`), validação (o valor tem que estar escrito na linha), categoria pela legenda → regra → IA → Outros, repetidos. No bot: PDF com `@conta` na legenda (ou pergunta a conta), 👁️ Ver o que vai para a IA, 🤖 Categorizar, resumo, ✅ Importar tudo, ❌ Cancelar, linhas que não entendi, `/importacoes` com ↩️ Desfazer importação. Sem alerta de orçamento na importação |
| `feat/f9-revisao` | 🏷️ Revisar por categoria: linhas paginadas, trocar a categoria de uma linha ou mover a categoria inteira, cada troca ensina a regra |
| `feat/f9-contas` | Transferências entre as suas contas (par de mesmo valor em até 2 dias, `[você]`, `own_transfer`), reaproveitando o outro lado se já existir. 💰 Ajustar o saldo inicial pelo saldo final do extrato. Fatura do cartão: compras, estornos, "Pagamento recebido" pulado, parcela "3/10" no período da fatura |
| `docs/f9-guia` | `docs/GUIA-DE-USO.md` (importação), `docs/OPERATIONS.md` (variáveis novas), `docs/SECURITY.md` (o que vai para a IA na importação), `VERSION` 1.1.0 |

**Como vai ficar:**
```
Você: 📄 extrato-inter-set-nov.pdf   (legenda: @inter)
Bot:  📄 Extrato @inter · 01/09 a 30/11
      Li 132 linhas. 🔒 Mascarei: seu nome (3×), CPF (1×), 12 nomes em Pix, 4 números.
      Nada foi enviado para a IA ainda.
      [👁️ Ver o que vai para a IA] [🤖 Categorizar] [❌ Cancelar]

Você: 🤖 Categorizar
Bot:  📥 Importação @inter · 01/09 a 30/11 (pendente)
      127 lançamentos · saídas R$ 9.842,10 · entradas R$ 10.500,00
      🍽️ Alimentação 38 · R$ 2.310,45
      🚗 Transporte 21 · R$ 640,90
      🏠 Moradia 3 · R$ 4.500,00
      …
      🔄 5 parecem transferências entre suas contas
      🔁 14 já estavam no bot (fora da importação)
      ⚠️ 2 linhas não entendi
      [✅ Importar tudo] [🏷️ Revisar por categoria]
      [🔄 Transferências] [⚠️ Não entendi] [❌ Cancelar]

Você: ✅ Importar tudo
Bot:  ✅ 127 lançamentos importados em @inter.
      O saldo final do extrato é R$ 1.234,56; no bot, R$ 980,00.
      [💰 Ajustar o saldo inicial] [Agora não]
```

**Fora desta fase:**
- PDF escaneado (sem texto) e envio do PDF inteiro para a IA;
- PDF com senha;
- OFX e CSV;
- leitor dedicado por banco (só se a IA ler mal algum layout);
- criar as parcelas futuras de uma compra vista na fatura;
- PDF de comprovante (continua: mande um print).

**Pronto quando:**
- um extrato de cada banco que você usa (conta e fatura) importa com as linhas certas, sem
  repetir o que já estava no bot;
- o 👁️ mostra o texto exato enviado, sem seu nome, CPF, agência, conta nem números de cartão;
- importar o mesmo arquivo de novo é recusado, e um extrato sobreposto não duplica nada;
- uma transferência entre duas contas importadas vira um só `transfer`;
- depois de ajustar o saldo, o `/saldo` bate com o saldo final do extrato;
- ↩️ Desfazer importação remove o lote inteiro;
- a v1.1.0 está publicada.

## Fase 10 — Painel financeiro local (v1.2.0)
**Objetivo:** uma página no navegador da sua máquina, só leitura, com a vida financeira de uma
vez: KPIs, para onde vai o dinheiro, o que já está comprometido, pontos de atenção e comentários
da IA sob demanda. Você pede o link com `/painel` no bot; o mesmo painel também sai como arquivo
HTML pelo Telegram. Decisões na [ADR 0018](decisions/0018-painel-local.md).
- ✅ Plano e ADR 0018 aprovados ([0045](changes/0045-fase-10-plano.md))
- ✅ `feat/f10-base` ([0046](changes/0046-fase-10-base.md))
- ✅ `feat/f10-graficos` ([0047](changes/0047-fase-10-graficos.md))
- ✅ `feat/f10-compromissos` ([0048](changes/0048-fase-10-compromissos.md))
- ✅ `feat/f10-atencao` ([0049](changes/0049-fase-10-atencao.md))
- ✅ `feat/f10-detalhes` ([0050](changes/0050-fase-10-detalhes.md))
- ✅ `feat/f10-arquivo` ([0051](changes/0051-fase-10-arquivo.md))
- ✅ `docs/f10-guia` ([0052](changes/0052-fase-10-guia.md)) — falta: merge do PR, tag `v1.2.0` e o uso real

| Branch | Entrega |
|---|---|
| `docs/f10-plano` | ADR 0018 (Proposta) e este plano |
| `feat/f10-base` | `internal/dashboard`: rotas no servidor HTTP (`Mount`), token → cookie, checagem de `Host`, CSP e cabeçalhos, só `GET`, layout e CSS embutidos (claro/escuro). `DASHBOARD_ENABLED`/`DASHBOARD_TOKEN`/`DASHBOARD_URL`, `HTTP_ADDR=127.0.0.1:8080` no `.env.example`. `/painel` no bot com o link. Aba Visão geral só com os KPIs (sobra, taxa de poupança, patrimônio, reserva, comprometido) e o patrimônio por conta. PRD atualizado |
| `feat/f10-graficos` | `internal/dashboard/chart` (SVG: barras, empilhadas, linhas, horizontais, mapa de calor; `<title>` com o valor; paleta acessível). Evolução de 12 meses, aba Para onde vai (categorias vs. anterior e média, tendência, fixo vs. variável, maiores gastos, onde mais gasta, mapa de calor) |
| `feat/f10-compromissos` | Aba Compromissos: faturas abertas e próximas, parcelas futuras por mês, recorrências dos próximos 30 dias, projeção do saldo para 30 dias |
| `feat/f10-atencao` | `app/attention.go` com as regras da ADR 0018 §4 (testes de tabela), aba Atenção e os 3 principais na Visão geral, cada um com o link para os lançamentos |
| `feat/f10-detalhes` | Filtros por mês, conta e categoria na query; aba Lançamentos paginada (a `Filter` do bot), aberta pelos cliques nos gráficos; "Gerar comentários" com o `app.Insights` (POST protegido, resultado em memória) |
| `feat/f10-arquivo` | `/painel arquivo [mês]` e `/painel arquivo resumido`: o mesmo template num HTML só, com o CSS e o JS embutidos, abas por JS, os 10 maiores lançamentos por categoria; botão 📄 Arquivo |
| `docs/f10-guia` | `docs/GUIA-DE-USO.md` (painel), `docs/OPERATIONS.md` (rodar local, túnel SSH na VPS), `docs/SECURITY.md` (o painel), `docs/ARCHITECTURE.md`, `VERSION` 1.2.0 |

**Como vai ficar:**
```
Você: /painel
Bot:  📊 Seu painel: http://127.0.0.1:8080/painel?t=…
      Abre só nesta máquina (na VPS, use o túnel SSH). O link vale até o app reiniciar.
      [📄 Arquivo do mês] [📄 Resumido]

Navegador — Visão geral · novembro/2026            [mês ▾] [conta ▾] [categoria ▾]
  Receitas R$ 10.500 (▲ 2%)   Despesas R$ 8.120 (▼ 5%)   Sobra R$ 2.380 · 23% da renda
  Patrimônio R$ 18.430         Reserva 2,1 meses          Comprometido 34% da renda
  ⚠️ Reserva abaixo de 3 meses (2,1)  ·  ⚠️ Alimentação 38% acima da média  ·  ⚠️ Spotify subiu 12%
  [gráfico: patrimônio em 12 meses]   [gráfico: receitas × despesas em 12 meses]
  Abas: Visão geral · Para onde vai · Compromissos · Atenção · Lançamentos
```

**Fora desta fase:**
- site público, login, HTTPS ou Mini App do Telegram (ADR 0018, alternativas);
- editar, confirmar ou lançar pelo painel (continua no bot);
- metas de longo prazo (ex.: "juntar R$ 20 mil até dezembro") e simulações;
- investimentos e rentabilidade (o bot não registra cotações);
- biblioteca de gráficos em JS.

**Pronto quando:**
- com `DASHBOARD_ENABLED=true`, o `/painel` manda o link e ele abre o painel na sua máquina;
- sem o token, com token errado ou com outro `Host`, a resposta é `404`; a página não chama nada
  fora da máquina (CSP);
- os totais de um mês no painel batem com os do `/relatorio` do mesmo mês;
- cada ponto de atenção mostra o número que o explica e leva aos lançamentos;
- clicar numa barra de categoria abre os lançamentos dela;
- `/painel arquivo` manda um HTML que abre no celular sem internet;
- abrir o painel não gasta IA; só "Gerar comentários" gasta;
- a v1.2.0 está publicada.

