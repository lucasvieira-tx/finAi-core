# finAi-core

Assistente financeiro pessoal no **Telegram**. Mande "gastei 45 no ifood", um áudio ou a foto do
comprovante: a IA entende, sugere a categoria e você confirma com um toque. Saldo, orçamentos,
recorrências e relatórios (gráficos, CSV, PDF), tudo pelo chat, e um painel local no navegador.

> ✅ **Status:** v1.2.0. O bot entende texto livre, mensagem de voz e a foto do comprovante com
> IA ("gastei 45,90 no ifood ontem") e pede confirmação; você organiza categorias e contas pelo bot, usa cartão com fatura e
> parcelas (`/fatura`, `/pagar`, `10x`) e edita ou exclui qualquer lançamento (✏️ Editar).
> Consultas por período e filtro (`/gastos mês passado #alimentacao`), perguntas ("quanto gastei
> com uber esse mês?"), `/relatorio` com gráficos e insights e `/exportar` em CSV ou PDF.
> Orçamentos com alertas (`/orcamento`), contas fixas que chegam para confirmar no dia
> (`/recorrente`) e resumos automáticos da semana e do mês.
> Backup diário criptografado fora da VPS com ensaio de restauração, `/status`, aviso no Telegram
> quando algo quebra e limites contra rajadas. Importação de extratos e faturas em PDF, com os
> dados pessoais mascarados antes da IA, transferências entre contas e ajuste do saldo. Painel
> no navegador (`/painel`) com KPIs, gráficos, compromissos e pontos de atenção, ou num arquivo
> HTML pelo bot. Veja o
> [roadmap](docs/ROADMAP.md) e o [guia de uso](docs/GUIA-DE-USO.md).

## Como vai funcionar

```
Você: gastei 45,90 no ifood ontem
Bot:  💸 Despesa · R$ 45,90 · Delivery (Alimentação) · Nubank · 20/12
      [✅ Confirmar] [🏷️ Categoria] [✏️ Editar] [❌ Cancelar]
```

## Stack

Go · Telegram Bot API · OpenAI · PostgreSQL · Docker Compose · VPS
(detalhes e status em [`docs/decisions/`](docs/decisions/))

## Documentação

| Documento | Conteúdo |
|---|---|
| [PRD](docs/PRD.md) | Requisitos do produto |
| [Roadmap](docs/ROADMAP.md) | Fases e versões |
| [Arquitetura](docs/ARCHITECTURE.md) | Organização do sistema |
| [Operação](docs/OPERATIONS.md) | Atualizar, voltar versão, backup, restaurar, avisos |
| [Segurança](docs/SECURITY.md) | Modelo de ameaça, revisão e troca de segredos |
| [Decisões (ADRs)](docs/decisions/) | Escolhas técnicas |
| [Fluxo de trabalho](docs/WORKFLOW.md) | Branches, commits, versionamento |
| [Mudanças](docs/changes/) · [CHANGELOG](CHANGELOG.md) | Histórico |
| [CLAUDE.md](CLAUDE.md) | Contexto para IAs |

## Como rodar

Requisitos: Docker com Compose. Para desenvolver: Go 1.27+, `golangci-lint` v2 e `sqlc`.

```bash
cp .env.example .env     # troque POSTGRES_PASSWORD (e a mesma senha em DATABASE_URL)
make up                  # sobe app + PostgreSQL
curl localhost:8080/healthz
```

Desenvolvimento: `make help` lista todos os comandos (`make test`, `make lint`, `make run`…).

**Produção (VPS):** instale com o [guia de deploy](deploy/README.md) e opere com o
[guia de operação](docs/OPERATIONS.md).
