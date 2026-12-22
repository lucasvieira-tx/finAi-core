# 0018 — Painel financeiro local no navegador

- **Status:** Aceita
- **Data:** 2026-12-22
- **Aprovado por:** João Lucas (2026-12-22)

## Contexto
Com o histórico da importação (ADR 0017), há dados para ver a vida financeira de uma vez:
patrimônio, para onde vai o dinheiro, o que já está comprometido, o que merece atenção. O
Telegram mostra isso em pedaços (`/saldo`, `/gastos`, `/relatorio`, `/fatura`, `/orcamentos`). Uma
página navegável, com filtros e gráficos, mostra tudo junto.

O PRD deixou o "dashboard web" de fora, porque os relatórios pelo Telegram bastavam e um site
na internet seria o primeiro ponto de entrada para os seus dados além do Telegram (ADR 0003: sem
API pública).

O que mudou:
- **Você vai rodar o finAi na sua própria máquina**, ao menos no começo. Na VPS, dá para chegar
  numa porta local por túnel SSH. Nos dois casos, o painel não precisa ficar exposto na internet.
- O app já tem um servidor HTTP (`internal/httpserver`, o `/healthz`), que o compose liga só em
  `127.0.0.1:8080` da máquina.

Restrições:
- **Só leitura.** Lançar, editar e confirmar continuam no bot. "A IA sugere, você confirma" não
  muda, e o painel não ganha formulários que precisariam de proteção contra CSRF.
- **Nada externo:** sem CDN, fonte ou script de fora. Isso evita vazar dados e funciona sem
  internet.
- **Os números são do código**, como no `/relatorio`. A IA, se usada, só vê agregados (ADR 0013 §5).
- A imagem continua distroless e o binário sem CGO.

## Decisão

**1. Onde fica: uma página servida pelo próprio app, só na máquina.**
- **Rotas novas no servidor HTTP que já existe:** `GET /painel` (e as abas, abaixo) e
  `GET /painel/static/...` (CSS e JS embutidos no binário com `embed`). Sem servidor ou porta
  nova.
- **Ligado por `DASHBOARD_ENABLED`**, que vem desligado por padrão. Desligado, as rotas não
  existem.
- **Endereço:**
  - no compose, já é `127.0.0.1:8080` da máquina;
  - para `make run`, o `.env.example` passa a sugerir `HTTP_ADDR=127.0.0.1:8080` (hoje é `:8080`,
    que aceita a rede toda). Com o painel ligado e um endereço que aceita a rede, o app avisa no
    log ao subir. O token e a checagem de `Host` (item 2) valem do mesmo jeito.
  - Na VPS: `ssh -L 8080:127.0.0.1:8080 usuario@vps` e o mesmo link.

**2. Quem entra: link com token, pedido no bot.**
- **`/painel` no bot** responde com o link `http://127.0.0.1:8080/painel?t=<token>` e um botão
  📄 Arquivo (item 6). O link só funciona na máquina que roda o app.
- **O token:**
  - tem 32 bytes aleatórios e é gerado ao subir (só em memória), ou fixo em `DASHBOARD_TOKEN`,
    se você quiser um favorito;
  - **nunca vai para o log**: o log de acesso não grava a query;
  - **no primeiro acesso, o token vira um cookie** (`HttpOnly`, `SameSite=Strict`, `Path=/painel`,
    validade de 12 h) e o app redireciona para `/painel` sem o token. Assim, ele não fica no
    histórico nem na barra de endereço;
  - um token errado responde `404`, sem dizer que o painel existe.
- **Contra outro site aberto no seu navegador (DNS rebinding):** o `Host` tem que ser
  `127.0.0.1:<porta>` ou `localhost:<porta>`; senão, `404`. Sem CORS.
- **Cabeçalhos:**
  - `Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'self'; frame-ancestors 'none'` (`form-action 'self'`: os filtros são um formulário `GET` para o próprio painel);
  - `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `Cache-Control: no-store`.
- **Só `GET`**, menos o botão de comentários do item 5. Qualquer outro método responde `405`.

**3. O que mostra.** Cada aba é uma URL (`/painel`, `/painel/gastos`, `/painel/compromissos`,
`/painel/atencao`, `/painel/lancamentos`). Os filtros vão na query
(`?mes=2026-11&conta=inter&cat=alimentacao`): dá para voltar, favoritar e abrir em outra aba.

| Aba | Conteúdo |
|---|---|
| **Visão geral** | KPIs do mês com a variação vs. o mês anterior e a média de 3 meses: receitas, despesas, **sobra** e **taxa de poupança**, **patrimônio**, **reserva em meses**, **comprometido**. Patrimônio por conta e a evolução em 12 meses. Os 3 pontos de atenção mais importantes |
| **Para onde vai** | Categorias e subcategorias (barras, com o mês anterior e a média), tendência de 12 meses por categoria, **fixo vs. variável**, maiores gastos, onde você mais gasta (por descrição), mapa de calor por dia da semana × semana do mês |
| **Compromissos** | Faturas abertas e as próximas, parcelas futuras mês a mês, recorrências dos próximos 30 dias e a **projeção do saldo** para 30 dias |
| **Atenção** | Todos os pontos de atenção (item 4), do mais ao menos importante, cada um com o link para os lançamentos que o explicam |
| **Lançamentos** | Lista filtrada e paginada (a mesma `Filter` do bot, ADR 0013), aberta pelos cliques nos gráficos |

**Definições** (só confirmados e já ocorridos, como no `/relatorio`; transferências não são
receita nem despesa):
- **Sobra** = receitas − despesas do período. **Taxa de poupança** = sobra ÷ receitas (só com
  receita > 0).
- **Patrimônio** = soma dos saldos de todas as contas. O cartão entra com o saldo dele: a fatura
  em aberto é negativa.
- **Reserva em meses** = saldo das contas que não são cartão ÷ média de despesas dos 3 últimos
  meses fechados.
- **Comprometido** = (faturas abertas + parcelas que ainda vão cair nos próximos 3 meses +
  recorrências de despesa dos próximos 30 dias) ÷ receita média dos 3 últimos meses fechados.
- **Fixo** = lançamentos de recorrência (`recurrence_id`) ou de parcelamento
  (`installment_group_id`). **Variável** = o resto.
- **Projeção de 30 dias** = saldo de hoje das contas que não são cartão − recorrências de
  despesa + recorrências de receita − faturas que vencem no período, dia a dia. É uma
  estimativa e está escrita assim na página.

**4. Pontos de atenção: regras no código, sem IA.** Cada regra tem um limiar fixo numa constante e
um texto que diz o número. Exemplo: "Alimentação: R$ 1.240 em novembro, 38% acima da média de
3 meses (R$ 900)". As primeiras regras:
- categoria ≥ 30% acima da média de 3 meses **e** pelo menos R$ 50 a mais;
- orçamento em ≥ 80%, ou no ritmo de passar de 100% (a regra de ritmo do ADR 0015 §2);
- sobra negativa no mês;
- reserva abaixo de 3 meses;
- comprometido acima de 30% da renda;
- recorrência com valor ≥ 10% acima da ocorrência anterior;
- gasto ≥ 3× a mediana da categoria (com pelo menos 5 lançamentos na categoria em 6 meses);
- **possível assinatura não cadastrada:** a mesma descrição, com valor até 5% diferente, em 3 meses
  seguidos, sem `/recorrente`.

As regras ficam num pacote do app com testes de tabela. Uma regra nova não muda o resto.

**5. Insights da IA: sob demanda.** A aba Visão geral tem um botão "Gerar comentários". Ele chama
o `app.Insights` que já existe (finalidade `insights`, só agregados, ADR 0013 §5) e guarda o
resultado em memória por mês. Abrir ou atualizar a página **não** chama a IA, então o custo só
existe quando você pede. É o único `POST` do painel. Ele exige o cookie do item 2, o cabeçalho
`Sec-Fetch-Site: same-origin` e um token anti-CSRF no formulário.

**6. O mesmo painel como arquivo.** `/painel arquivo [mês]` (ou o botão 📄 Arquivo) manda um
`painel-2026-11.html` pelo Telegram, para abrir no celular longe da máquina.
- O HTML é gerado pelos **mesmos templates**, com o CSS e o JS embutidos no arquivo e todas as abas
  numa página só (troca de aba por JS, sem servidor).
- Ele leva só o mês pedido e os 12 meses de histórico. A aba Lançamentos fica limitada aos
  10 maiores de cada categoria.
- `/painel arquivo resumido` tira descrições e contas: só totais e categorias, para mostrar a
  alguém.

**7. Gráficos: SVG gerado em Go, sem biblioteca de JavaScript.**
- Um pacote novo `internal/dashboard/chart` desenha barras, barras empilhadas, linhas,
  barras horizontais e o mapa de calor como **SVG no HTML** (`html/template`).
- Cada barra ou ponto tem `<title>` (a dica com o valor, no mouse ou num toque longo) e, na página
  ao vivo, é um link para a aba Lançamentos já filtrada.
- O JS próprio é pequeno (abas do arquivo, mostrar/esconder tabela) e funciona sem ele.
- O `gonum/plot` continua nos PNG do Telegram.
- Cores e acessibilidade seguem um conjunto único: paleta testada para daltonismo, nunca só a cor
  para dizer algo (o valor e o sinal vão no texto), modo claro e escuro pelo
  `prefers-color-scheme`.

**8. Código.**
- **`internal/app/dashboard.go`:** `Ledger.Dashboard(ctx, DashboardQuery{Month, Account,
  Category})` → `Dashboard{KPIs, Accounts, Months, Categories, Fixed, Bills, Parcels,
  Recurring, Projection, Attention}`. Reaproveita `Sum`, `ByCategory`, `Report`, `Budgets`,
  `Bills`, `Recurrences` e o que faltar vira query nova em `queries/dashboard.sql`.
- **`internal/app/attention.go`:** as regras do item 4.
- **`internal/dashboard`:** templates, CSS, JS, o `chart`, o handler HTTP (token, cookie, `Host`,
  cabeçalhos) e `RenderFile` (item 6). Como o `report`, ele só recebe dados prontos do app: não
  acessa o banco nem a IA.
- **`internal/httpserver`:** ganha um jeito de montar rotas de fora (`Mount(prefix, handler)`).
- **Bot:** `telegram/dashboard.go` (`/painel`, `/painel arquivo`, botão `pnl:`).

**9. Configuração:**

| Variável | Para quê |
|---|---|
| `DASHBOARD_ENABLED` | `true` liga o painel (padrão `false`) |
| `DASHBOARD_TOKEN` | Opcional: token fixo (≥ 32 caracteres) para guardar um favorito. Vazio = um novo a cada vez que o app sobe |
| `DASHBOARD_URL` | O endereço que o `/painel` manda no link (padrão `http://127.0.0.1:8080`). Mude se usar outra porta no túnel |

Sem banco novo: nenhuma migration. Sem biblioteca nova: `html/template`, `embed` e `net/http`
são do Go.

## Alternativas consideradas
- **Site público na VPS (domínio, HTTPS, login):** dá para abrir de qualquer lugar. Rejeitado
  agora: é a mudança mais arriscada do projeto (porta aberta, login para manter, certificado) para
  um usuário só. O túnel SSH dá o mesmo resultado sem expor nada. Pode voltar numa ADR futura.
- **Mini App do Telegram:** bonito, dentro do Telegram, mas exige um endereço HTTPS público, que é
  o mesmo problema. Rejeitado.
- **Só o arquivo HTML pelo bot:** nada de servidor, mas cada filtro seria um arquivo novo, e os
  cliques não chegam nos lançamentos. Fica como complemento (item 6).
- **Biblioteca de gráficos em JS (Apache ECharts, Chart.js):** interativa e pronta. Rejeitada como
  base: mais um pacote para manter e auditar dentro do binário (o ECharts tem cerca de 1 MB),
  exige JS para mostrar qualquer número e afrouxa a CSP. O SVG em Go é testável por snapshot,
  funciona igual no arquivo e não tem dependência. Se faltar interatividade, uma ADR pode trazer
  uma delas depois.
- **Grafana/Metabase lendo o PostgreSQL:** painéis prontos, mas é outro serviço, outro login, e
  as regras (fixo, comprometido, atenção) teriam que ser refeitas em SQL fora do app. Rejeitado.
- **Editar pelo painel:** cômodo, mas exige proteção de formulários e duplica as regras do bot.
  Rejeitado: o painel é só leitura.
- **Gin, chi ou outro roteador:** o `net/http` do Go (1.22+) já tem rotas por método e caminho.
  Rejeitado, como na ADR 0003.

## Consequências
- O PRD muda: o "dashboard web" sai de "fora do escopo" e entra como "painel local, só leitura".
  O PRD foi atualizado na aceitação.
- Uma superfície nova, ainda que local. A proteção é o endereço local, o token que vira cookie, a
  checagem de `Host`, a CSP estrita e o acesso só de leitura. Tudo isso vai para o
  `docs/SECURITY.md` com testes (token errado, `Host` errado, cabeçalhos, método).
- Os números do painel e os do bot vêm das mesmas funções do app. O mesmo mês dá o mesmo total
  no `/relatorio` e no painel, e um teste confere isso.
- O arquivo HTML tem os seus dados (menos no "resumido"). Ele fica no cache do Telegram e onde você
  o salvar, como hoje o CSV e o PDF do `/exportar`.
- Rodando local, o painel só responde com a máquina ligada. É o mesmo para o bot e para os jobs
  agendados.
- Mais código de interface: templates e SVG. Os testes renderizam a página com dados fixos e
  conferem os valores no HTML. Os gráficos têm testes de snapshot.
