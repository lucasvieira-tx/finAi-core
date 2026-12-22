# Registro de decisões (ADR)

Cada decisão de arquitetura ou stack vira um arquivo `NNNN-titulo.md`, usando `TEMPLATE.md`.
Status possíveis: **Proposta** → **Aceita** / **Rejeitada** → (depois) **Substituída por NNNN**.

Decisões estruturais **só passam a Aceita com aprovação do dono do projeto.**

| # | Decisão | Status |
|---|---|---|
| 0001 | Telegram em vez de WhatsApp | Aceita |
| 0002 | PostgreSQL em vez de MongoDB | Aceita |
| 0003 | Remover Gin e Airflow/Temporal; usar net/http e scheduler interno | Aceita |
| 0004 | Bibliotecas: Telegram, OpenAI, migrations, queries | Aceita |
| 0005 | Go 1.24+ e monólito modular | Aceita |
| 0006 | Telegram por long polling (webhook opcional depois) | Aceita |
| 0007 | Deploy: imagem no GHCR + compose de produção na VPS | Aceita |
| 0008 | Uso da OpenAI: structured outputs, validação, regras aprendidas, teto de custo | Aceita |
| 0009 | Entradas em duas etapas por resposta à mensagem do bot (`pending_inputs`) | Aceita |
| 0010 | Contas, cartão de crédito, faturas e parcelas | Aceita |
| 0011 | Áudio e foto de comprovante com a IA (transcrição, imagem, limites, custo) | Aceita |
| 0012 | Comprovantes guardados no PostgreSQL (`attachments`) | Aceita |
| 0013 | Consultas, perguntas em linguagem natural, relatórios e exportação | Aceita |
| 0014 | Gráficos com `gonum/plot` e PDF com `go-pdf/fpdf` | Aceita |
| 0015 | Orçamentos, recorrências e agendador próprio (`job_runs`) | Aceita |
| 0016 | Backup automático, observabilidade pelo bot e limites de uso | Aceita |
| 0017 | Importação de extratos em PDF (leitura local, máscaras antes da IA, importação pendente) | Aceita |
| 0018 | Painel financeiro local no navegador (só leitura, token, SVG em Go, arquivo pelo bot) | Proposta |
