# Fluxo de trabalho

Regras para qualquer pessoa ou IA que trabalhe neste repositório.

## 1. Fases e aprovação

1. Antes de começar uma fase, a IA apresenta o **plano da fase** (o que será feito, os branches
   e o que precisa de aprovação).
2. O dono aprova ou ajusta. Só então começa a implementação.
3. **Mudanças estruturais** (stack, bibliotecas, banco, estrutura de pastas, infraestrutura)
   exigem uma ADR em `docs/decisions/` com status *Proposta*, e só são implementadas depois que
   ela vira *Aceita*.
4. Ao final da fase: resumo do que foi feito, o que ficou de fora e os próximos passos.

## 2. Branches: um por escopo de mudança

- `main` é sempre estável. Nada é commitado direto nela.
- Um branch por escopo (uma feature, um fix, um conjunto de docs):

| Prefixo | Uso | Exemplo |
|---|---|---|
| `feat/` | funcionalidade nova | `feat/f2-telegram-comandos` |
| `fix/` | correção | `fix/f3-valor-com-virgula` |
| `docs/` | só documentação | `docs/f0-prd` |
| `chore/` | infra, build, CI, deps | `chore/f1-docker-compose` |
| `refactor/` | refatoração sem mudar comportamento | `refactor/f4-store-interfaces` |

  O `fN` indica a fase. Em sessões do Claude Code na nuvem, o ambiente pode impor um nome
  `claude/...`. Nesse caso use o nome imposto e registre o escopo no arquivo de mudança.
- Integração em `main` via **Pull Request**, revisado pelo dono.
- **PRs empilhados** (um PR com base no branch de outro): o repositório deve ter
  *Settings → General → "Automatically delete head branches"* ativado. Assim, ao mergear o PR de
  baixo, o GitHub muda a base do próximo para `main` sozinho. Sem isso, os merges caem no branch
  anterior e não chegam em `main` (aconteceu na Fase 1, corrigido no PR #5). Na dúvida, prefira
  PRs independentes com base em `main`, mergeados em ordem.

## 3. Commits: Conventional Commits

```
<tipo>(<escopo opcional>): <resumo no imperativo, em português>

feat(telegram): adiciona comando /gasto
fix(money): corrige parsing de valores com vírgula
docs: adiciona PRD
```

Tipos: `feat`, `fix`, `docs`, `chore`, `refactor`, `test`, `perf`, `ci`, `build`.

## 4. Versionamento: SemVer

- `MAJOR.MINOR.PATCH`, com a versão atual no arquivo `VERSION`.
- Antes do 1.0: **cada fase concluída sobe o MINOR** (Fase 0 → 0.1.0, Fase 1 → 0.2.0…).
  Correções entre fases sobem o PATCH.
- Ao mergear uma fase em `main`: tag anotada `vX.Y.Z`, **criada pelo dono** (as sessões do
  Claude Code na nuvem não conseguem publicar tags). A IA informa o commit e o comando.
- **1.0.0** = Fase 8 concluída, em produção na VPS.

## 5. Documentação obrigatória a cada mudança

Todo branch que muda comportamento, estrutura ou configuração precisa ter:

1. **`CHANGELOG.md`**: entrada em `[Não lançado]` (formato *Keep a Changelog*). Na release, a
   seção vira `[X.Y.Z] - data`.
2. **`docs/changes/NNNN-<slug>.md`**: a explicação da mudança ou feature, usando
   `docs/changes/TEMPLATE.md` (o que, por quê, como funciona, como testar, impactos).
3. **ADR** em `docs/decisions/`, se houve decisão estrutural.
4. Atualização de `docs/ROADMAP.md` (status), e de `CLAUDE.md`/`docs/ARCHITECTURE.md` se o
   contexto mudou.

## 6. Definição de pronto

- [ ] Build e testes passando (`make test`, depois da Fase 1)
- [ ] Lint sem erros
- [ ] Documentação do item 5 feita
- [ ] Testado manualmente quando envolve o bot (passos no arquivo de mudança)
