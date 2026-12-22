# PRD — finAi-core

> **Status:** Rascunho v1 · **Última atualização:** 2026-12-21 · **Dono:** João Lucas
> Decisões técnicas aprovadas: ver `docs/decisions/`.

---

## 1. Visão

Um assistente financeiro pessoal no **Telegram**. Você registra receitas e despesas do jeito
que fala: texto livre, áudio ou foto do comprovante. Uma IA transforma isso em lançamentos
estruturados e categorizados. Pelo próprio bot você consulta saldo, acompanha orçamentos e
recebe relatórios.

**Problema:** controlar gastos em planilhas ou apps exige disciplina e muitos toques. O
registro é chato, então é abandonado.

**Solução:** registrar um gasto tem que levar menos de 5 segundos e caber em uma mensagem,
no app de mensagens que você já usa o dia todo.

## 2. Usuário

- **Usuário único:** o dono do projeto. Não há cadastro nem multi-tenant.
- O acesso é restrito por whitelist do `user_id` do Telegram. Qualquer outra pessoa é ignorada.
- Moeda principal: **BRL**. Idioma: **português (pt-BR)**. Fuso: `America/Sao_Paulo`.

## 3. Objetivos e métricas de sucesso

| Objetivo | Métrica | Meta |
|---|---|---|
| Registro sem atrito | Tempo da mensagem até o lançamento confirmado | < 5 s (texto), < 15 s (áudio/foto) |
| IA confiável | % de lançamentos aceitos sem correção | ≥ 85% |
| Categorização útil | % de sugestões de categoria aceitas | ≥ 80% |
| Hábito | Dias com pelo menos 1 registro / mês | ≥ 20 |
| Custo baixo | Custo da API OpenAI / mês | < US$ 5 |

## 4. Escopo

### 4.1 Dentro do escopo (produto completo)

1. Registro de transações por **texto**, **áudio** e **foto de comprovante**
2. **Sugestão automática de categoria** pela IA, com confirmação ou correção em 1 toque
3. **Categorias personalizáveis** (criar, renomear, arquivar, subcategorias)
4. **Contas e cartões** (conta corrente, carteira, cartão de crédito com fechamento e vencimento)
5. **Consultas** pelo bot: saldo, gastos por período ou categoria, últimos lançamentos
6. **Perguntas em linguagem natural** ("quanto gastei com mercado em novembro?")
7. **Orçamentos** por categoria, com alertas de 80% e 100%
8. **Transações recorrentes** (aluguel, assinaturas, salário)
9. **Relatórios**: resumo semanal e mensal automático, relatório sob demanda, exportação
   **CSV** e **PDF**, gráficos em imagem
10. Editar, excluir e desfazer lançamentos
11. **Painel local** no navegador, só leitura (ADR 0018): KPIs, para onde vai o dinheiro,
    compromissos, pontos de atenção; também como arquivo HTML pelo bot

### 4.2 Fora do escopo (por ora)

- Site público na internet, login ou edição pelo navegador (o painel é local e só leitura, ADR 0018)
- Multiusuário ou compartilhamento familiar
- Integração bancária automática (Open Finance)
- Investimentos e cotações
- Multimoeda (pode entrar no futuro)

## 5. Onde a IA entra (OpenAI)

A IA **não decide sozinha**: ela propõe, e o usuário confirma. Toda saída da IA é validada
por código (schema estruturado) antes de ser gravada.

| # | Uso | Entrada → Saída | Fase |
|---|---|---|---|
| 1 | **Extração de transação** | "gastei 45,90 no ifood ontem no nubank" → `{tipo, valor, descrição, data, conta, categoria_sugerida}` | 3 |
| 2 | **Sugestão de categoria** | Descrição + histórico de categorias do usuário → categoria e confiança | 3 |
| 3 | **Transcrição de áudio** | Mensagem de voz (OGG) → texto, que segue para o item 1 | 5 |
| 4 | **Leitura de comprovante** | Foto → `{estabelecimento, valor, data, forma_pagamento}` | 5 |
| 5 | **Perguntas em linguagem natural** | "quanto gastei com uber esse mês?" → consulta estruturada (filtros), executada pelo backend. A IA nunca escreve SQL | 6 |
| 6 | **Insights em relatórios** | Agregados do mês → 3 a 5 observações curtas ("delivery subiu 40% vs. outubro") | 6 |

**Estratégia para melhorar com o tempo (sem treinar modelo):**
- Regras aprendidas: quando o usuário corrige "ifood → Alimentação/Delivery", o sistema grava
  um mapeamento `descrição normalizada → categoria`. Da próxima vez a regra é aplicada **antes**
  da IA, o que é mais rápido, mais barato e determinístico.
- Few-shot dinâmico: os últimos lançamentos parecidos entram no prompt como exemplos.

**Controle de custo:** o modelo é configurável por variável de ambiente (um modelo mais barato
para extração, outro para insights), há limite de tokens por chamada e o uso de cada chamada
fica registrado.

## 6. Requisitos funcionais

### RF-01 Registro por texto
- O usuário envia texto livre e o bot responde com um **cartão de confirmação**:
  `💸 Despesa · R$ 45,90 · Delivery (Alimentação) · Nubank · 20/12`
  com os botões `✅ Confirmar` `🏷️ Categoria` `✏️ Editar` `❌ Cancelar`.
- Se faltar o valor, o bot pergunta. Os padrões são data = hoje e conta = conta padrão.
- Também funciona por comando estruturado: `/gasto 45.90 ifood`, `/receita 5000 salário`.

### RF-02 Registro por áudio
- O usuário envia uma mensagem de voz, que é transcrita. O texto transcrito aparece no cartão
  de confirmação e o fluxo segue igual ao RF-01.

### RF-03 Registro por foto de comprovante
- A foto é lida pela IA (vision), que extrai os dados e mostra o cartão de confirmação.
- A imagem fica guardada e vinculada à transação (pode ser consultada depois).

### RF-04 Categorias
- Um conjunto inicial padrão é criado no primeiro uso (Alimentação, Transporte, Moradia, Saúde,
  Lazer, Educação, Assinaturas, Compras, Salário, Outros…).
- `/categorias`: listar, criar, renomear, arquivar e criar subcategorias.
- Categorias arquivadas não aparecem em sugestões, mas o histórico é mantido.

### RF-05 Contas e cartões
- CRUD de contas: tipo (corrente, carteira, poupança, cartão de crédito) e saldo inicial.
- Cartão de crédito: dia de fechamento e de vencimento, fatura atual e próxima.
- Transferência entre contas (não conta como despesa ou receita).
- Parcelamento: "comprei tv 3000 em 10x no cartão" gera 10 lançamentos futuros.

### RF-06 Consultas
- `/saldo`: saldo por conta e total.
- `/extrato [período]`: últimos lançamentos, com paginação por botões.
- `/gastos [período] [categoria]`: total e top categorias.
- Pergunta livre em linguagem natural (ver IA #5).

### RF-07 Edição
- Cada lançamento tem botões de editar e excluir. `/desfazer` remove o último lançamento.

### RF-08 Orçamentos
- `/orcamento Alimentação 1500`: limite mensal por categoria.
- Alertas automáticos ao atingir 80% e 100%. `/orcamentos` mostra o progresso.

### RF-09 Recorrências
- Cadastro de lançamentos recorrentes (mensal, semanal, anual).
- No dia, o bot cria o lançamento como **pendente** e pede confirmação ("O aluguel de R$ 1.800
  foi pago?").

### RF-10 Relatórios
- **Resumo semanal** automático (domingo à noite) e **mensal** (dia 1).
- `/relatorio [mês]`: texto + gráfico (pizza por categoria, barras de evolução) + insights.
- `/exportar [período] [csv|pdf]`: arquivo enviado no chat.

### RF-11 Painel local (ADR 0018)
- `/painel` manda o link do painel, que abre só na máquina que roda o app (na VPS, por túnel SSH).
- Abas: visão geral (KPIs), para onde vai, compromissos, atenção e lançamentos; filtros de mês,
  conta e categoria; clique num gráfico abre os lançamentos.
- Pontos de atenção por regras no código; comentários da IA só quando pedidos.
- `/painel arquivo [mês]`: o mesmo painel num HTML único (e `resumido`, sem descrições e contas).

## 7. Requisitos não funcionais

| ID | Requisito |
|---|---|
| RNF-01 | **Segurança:** só o `user_id` autorizado é atendido. O webhook valida o `secret_token`. Segredos ficam apenas em variáveis de ambiente |
| RNF-02 | **Precisão monetária:** valores em centavos (inteiro), nunca em float |
| RNF-03 | **Confiabilidade:** se a IA falhar, o registro por comando estruturado continua funcionando |
| RNF-04 | **Backup:** dump diário do banco com retenção de 30 dias, restauração documentada |
| RNF-05 | **Observabilidade:** logs estruturados (JSON), health check, registro de custo da IA |
| RNF-06 | **Deploy:** um comando (`docker compose up -d`) em VPS |
| RNF-07 | **Testes:** unidade para regras de negócio, testes de integração com banco real em container |
| RNF-08 | **Privacidade:** dados financeiros não são logados por completo. Prompts enviam só o necessário |
| RNF-09 | **Idempotência:** updates do Telegram reprocessados não geram lançamento duplicado |

## 8. Modelo de dados (alto nível)

```
accounts        (id, name, type, initial_balance_cents, closing_day, due_day, archived_at)
categories      (id, name, parent_id, kind[income|expense], icon, archived_at)
transactions    (id, kind[income|expense|transfer], amount_cents, description, occurred_at,
                 account_id, category_id, transfer_account_id, status[pending|confirmed],
                 source[text|audio|photo|command|recurring], installment_group_id,
                 installment_n, installment_total, created_at, updated_at, deleted_at)
attachments     (id, transaction_id, telegram_file_id, path, mime, created_at)
category_rules  (id, pattern, category_id, hits, created_at)     -- aprendizado por correção
budgets         (id, category_id, month, limit_cents)
recurrences     (id, template_json, rule[monthly|weekly|yearly], next_run_at, active)
ai_calls        (id, purpose, model, input_tokens, output_tokens, cost_usd, latency_ms, created_at)
processed_updates (update_id PK, processed_at)                   -- idempotência
```

## 9. Arquitetura (resumo)

```
Telegram ──webhook──▶ [Go app] ──▶ handlers ──▶ services ──▶ repository ──▶ PostgreSQL
                          │                         │
                          │                         └──▶ OpenAI (extração, transcrição, vision, insights)
                          └── scheduler interno (cron): recorrências, resumos, alertas, backup
```

Detalhes em `docs/ARCHITECTURE.md`.

## 10. Fases

Veja `docs/ROADMAP.md`. Em resumo:

| Fase | Entrega | Versão |
|---|---|---|
| 0 | Documentação, PRD, decisões | v0.1.0 |
| 1 | Fundação: estrutura Go, config, banco, migrations, Docker, CI | v0.2.0 |
| 2 | Bot Telegram + registro por comando + deploy na VPS | v0.3.0 |
| 3 | IA no texto: extração + sugestão de categoria + confirmação | v0.4.0 |
| 4 | Categorias personalizáveis, contas e cartões, edição | v0.5.0 |
| 5 | Áudio e foto de comprovante | v0.6.0 |
| 6 | Consultas, perguntas em linguagem natural, relatórios e exportação | v0.7.0 |
| 7 | Orçamentos, recorrências, resumos automáticos | v0.8.0 |
| 8 | Robustez: backups, observabilidade, hardening → **v1.0.0** | v1.0.0 |

## 11. Riscos

| Risco | Mitigação |
|---|---|
| IA extrai valor errado | Confirmação obrigatória antes de gravar; validação de schema |
| Custo da OpenAI cresce | Regras aprendidas antes da IA, modelo barato, registro de custo |
| Indisponibilidade da OpenAI | Fallback para comandos estruturados |
| Perda de dados na VPS | Backup diário + cópia externa |
| Vazamento do token do bot | Token só no `.env`, rotação documentada |

## 12. Questões em aberto

- ~~Destino da cópia externa do backup~~ — decidido na ADR 0016: qualquer remote do rclone,
  criptografado; recomendado o Cloudflare R2.
- Domínio e HTTPS para o webhook na VPS (ou long polling para começar) — decidir na Fase 2.
