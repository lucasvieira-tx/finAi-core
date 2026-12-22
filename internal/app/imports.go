package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/lucasvieira-tx/finAi-core/internal/ai"
	"github.com/lucasvieira-tx/finAi-core/internal/domain/money"
	"github.com/lucasvieira-tx/finAi-core/internal/statement"
	"github.com/lucasvieira-tx/finAi-core/internal/store/postgres/sqlcgen"
)

// Importação de extratos em PDF (ADR 0017): o texto é lido e mascarado em statement; aqui a IA
// estrutura as linhas mascaradas, o código confere cada uma, e tudo vira uma importação pendente.

// Limites da importação.
const (
	MaxImportBytes     = 10 << 20 // ADR 0017 §1
	DefaultImportLines = 1000     // linhas de movimento por arquivo (IMPORT_MAX_LINES)
	MaxImportPastDays  = 730      // 2 anos
	importChunkLines   = 100      // linhas por chamada à IA (ADR: até 150)
	importContextLines = 8        // linhas anteriores repetidas como contexto (data do grupo)
	importDraftTTL     = time.Hour
	importMaxDrafts    = 10
	importAITimeout    = 2 * time.Minute
	importOutputTokens = 12000
)

// Erros da importação. Os de statement (ErrNotPDF, ErrEncrypted…) e os de ai também passam.
var (
	ErrImportOff         = errors.New("importação desligada")
	ErrImportTooBig      = errors.New("arquivo grande demais")
	ErrDraftNotFound     = errors.New("o extrato lido não está mais na memória")
	ErrImportNoAccount   = errors.New("escolha a conta do extrato")
	ErrImportNotPending  = errors.New("a importação não está pendente")
	ErrImportNotFound    = errors.New("importação não encontrada")
	ErrImportNotUndoable = errors.New("só uma importação confirmada pode ser desfeita")
)

// AlreadyImportedError: o mesmo arquivo já tem uma importação ativa.
type AlreadyImportedError struct {
	ID        int64
	Status    string
	CreatedAt time.Time
}

func (e *AlreadyImportedError) Error() string {
	return fmt.Sprintf("extrato já importado (#%d)", e.ID)
}

// ImportStore são as operações de banco da importação (implementado por postgres.Store).
type ImportStore interface {
	CreateImportWithTransactions(ctx context.Context, imp sqlcgen.CreateImportParams, rows []sqlcgen.CreateImportedTransactionParams) (sqlcgen.Import, error)
	ConfirmImport(ctx context.Context, id int64) (int64, bool, error)
	CancelImport(ctx context.Context, id int64) (bool, error)
	DeleteImport(ctx context.Context, id int64) (int64, bool, error)
	GetImport(ctx context.Context, id int64) (sqlcgen.GetImportRow, error)
	FindImportBySHA256(ctx context.Context, fileSha256 string) (sqlcgen.FindImportBySHA256Row, error)
	ListImports(ctx context.Context, limit int32) ([]sqlcgen.ListImportsRow, error)
	ExistingImportLineHashes(ctx context.Context, arg sqlcgen.ExistingImportLineHashesParams) ([]string, error)
	ImportCategoryTotals(ctx context.Context, importID *int64) ([]sqlcgen.ImportCategoryTotalsRow, error)
	importReviewStore
	importAccountsStore
}

// ImporterOptions configura o Importer.
type ImporterOptions struct {
	OwnerNames []string // IMPORT_OWNER_NAMES: viram "[você]"
	MaxLines   int      // IMPORT_MAX_LINES; padrão DefaultImportLines
}

// Importer conduz a importação: ler → (você confere) → categorizar → (você confirma).
type Importer struct {
	ledger *Ledger
	store  ImportStore
	ai     StructuredAI
	opt    ImporterOptions
	loc    *time.Location

	mu     sync.Mutex
	drafts map[string]*ImportDraft
	failed map[int64][]statement.Line  // linhas que não entraram, para o ⚠️ (só em memória)
	dups   map[int64][]ImportDuplicate // linhas que ficaram de fora por repetidas (só em memória)
}

// NewImporter cria o Importer. ai pode ser nil (importação desligada).
func NewImporter(l *Ledger, store ImportStore, client StructuredAI, loc *time.Location, opt ImporterOptions) *Importer {
	if opt.MaxLines <= 0 {
		opt.MaxLines = DefaultImportLines
	}
	if loc == nil {
		loc = time.UTC
	}
	return &Importer{ledger: l, store: store, ai: client, opt: opt, loc: loc,
		drafts: map[string]*ImportDraft{}, failed: map[int64][]statement.Line{}, dups: map[int64][]ImportDuplicate{}}
}

// Enabled indica se dá para importar (a IA está ligada).
func (im *Importer) Enabled() bool {
	if im == nil || im.ai == nil {
		return false
	}
	if e, ok := im.ai.(interface{ Enabled() bool }); ok {
		return e.Enabled()
	}
	return true
}

// ImportFile é o PDF recebido.
type ImportFile struct {
	Data    []byte
	Caption string // "@conta" e "#categoria" (vale para todas as linhas do tipo dela)
}

// ImportDraft é um extrato lido e ainda não enviado à IA. Fica só em memória (o PDF não é
// guardado, ADR 0017 §1).
type ImportDraft struct {
	Key       string
	Statement statement.Statement
	SHA256    string
	Account   *Account // nil: ainda não escolhida
	Tag       string   // #tag da legenda, sem "#"
	CreatedAt time.Time
}

// Read lê o PDF e o guarda como rascunho. Nada vai para a IA aqui.
func (im *Importer) Read(ctx context.Context, f ImportFile) (ImportDraft, error) {
	if !im.Enabled() {
		return ImportDraft{}, ErrImportOff
	}
	if len(f.Data) > MaxImportBytes {
		return ImportDraft{}, ErrImportTooBig
	}
	sum := sha256.Sum256(f.Data)
	hash := hex.EncodeToString(sum[:])
	prev, err := im.store.FindImportBySHA256(ctx, hash)
	switch {
	case err == nil:
		return ImportDraft{}, &AlreadyImportedError{ID: prev.ID, Status: prev.Status, CreatedAt: prev.CreatedAt}
	case !errors.Is(err, pgx.ErrNoRows):
		return ImportDraft{}, fmt.Errorf("app: procurando importação do arquivo: %w", err)
	}

	d := ImportDraft{SHA256: hash, CreatedAt: im.ledger.now()}
	for _, w := range strings.Fields(f.Caption) {
		switch {
		case len(w) > 1 && w[0] == '@' && d.Account == nil:
			a, err := im.ledger.ResolveAccount(ctx, w[1:])
			if err != nil {
				return ImportDraft{}, err
			}
			d.Account = &a
		case len(w) > 1 && w[0] == '#' && d.Tag == "":
			d.Tag = w[1:]
			if err := im.checkTag(ctx, d.Tag); err != nil {
				return ImportDraft{}, err
			}
		}
	}

	st, err := statement.Read(f.Data, statement.Options{OwnerNames: im.opt.OwnerNames, MaxLines: im.opt.MaxLines})
	if err != nil {
		return ImportDraft{}, err
	}
	d.Statement = st
	d.Key = randomKey()

	im.mu.Lock()
	defer im.mu.Unlock()
	im.gcLocked()
	im.drafts[d.Key] = &d
	return d, nil
}

// checkTag: a #tag da legenda precisa existir como despesa ou como receita.
func (im *Importer) checkTag(ctx context.Context, tag string) error {
	var first error
	for _, k := range []Kind{KindExpense, KindIncome} {
		cats, err := im.ledger.store.ListActiveCategories(ctx, string(k))
		if err != nil {
			return fmt.Errorf("app: categorias: %w", err)
		}
		_, err = matchTag(cats, k, tag)
		if err == nil {
			return nil
		}
		if first == nil {
			first = err
		}
	}
	return first
}

// Draft devolve o rascunho.
func (im *Importer) Draft(key string) (ImportDraft, error) {
	im.mu.Lock()
	defer im.mu.Unlock()
	im.gcLocked()
	d, ok := im.drafts[key]
	if !ok {
		return ImportDraft{}, ErrDraftNotFound
	}
	return *d, nil
}

// SetDraftAccount escolhe a conta do rascunho.
func (im *Importer) SetDraftAccount(ctx context.Context, key string, accountID int64) (ImportDraft, error) {
	accs, err := im.ledger.Accounts(ctx)
	if err != nil {
		return ImportDraft{}, err
	}
	var acc *Account
	for i := range accs {
		if accs[i].ID == accountID {
			acc = &accs[i]
		}
	}
	if acc == nil {
		return ImportDraft{}, ErrNotFound
	}
	im.mu.Lock()
	defer im.mu.Unlock()
	d, ok := im.drafts[key]
	if !ok {
		return ImportDraft{}, ErrDraftNotFound
	}
	d.Account = acc
	return *d, nil
}

// DropDraft descarta o rascunho (❌ antes de enviar à IA).
func (im *Importer) DropDraft(key string) {
	im.mu.Lock()
	defer im.mu.Unlock()
	delete(im.drafts, key)
}

func (im *Importer) gcLocked() {
	now := im.ledger.now()
	for k, d := range im.drafts {
		if now.Sub(d.CreatedAt) > importDraftTTL {
			delete(im.drafts, k)
		}
	}
	for len(im.drafts) >= importMaxDrafts {
		var oldest string
		for k, d := range im.drafts {
			if oldest == "" || d.CreatedAt.Before(im.drafts[oldest].CreatedAt) {
				oldest = k
			}
		}
		delete(im.drafts, oldest)
	}
}

func randomKey() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ImportCategory é uma linha do resumo.
type ImportCategory struct {
	Kind  Kind
	Name  string
	Count int
	Cents int64
}

// ImportSummary é o resumo de uma importação.
type ImportSummary struct {
	ID            int64 // 0: nada a importar (tudo repetido ou não entendido)
	Status        string
	AccountName   string
	From, To      time.Time // dias (meia-noite no fuso)
	Count         int
	ExpenseCts    int64
	IncomeCts     int64
	Categories    []ImportCategory
	Skipped       int               // já estavam no bot
	FailedCount   int               // não entendidas
	Failed        []statement.Line  // as não entendidas (se ainda em memória)
	Duplicates    []ImportDuplicate // as repetidas (se ainda em memória)
	Transfers     int               // linhas que viraram transferência entre suas contas
	TransferCts   int64
	TransferHints int       // linhas que parecem transferência (só pendente)
	Closing       *int64    // saldo final impresso no extrato (nil se não tem)
	ClosingOn     time.Time // dia desse saldo
}

// importItem é um movimento devolvido pela IA. Valor e data vêm como texto (nada de float).
type importItem struct {
	Line        int    `json:"line"`
	Date        string `json:"date"`
	Amount      string `json:"amount"`
	Kind        string `json:"kind"`
	Description string `json:"description"`
	CategoryTag string `json:"category_tag"`
	Installment string `json:"installment"` // "3/10" numa fatura; "" se não for parcela
}

type importExtraction struct {
	Movements          []importItem `json:"movements"`
	ClosingBalance     string       `json:"closing_balance"`      // "" se o bloco não tem o saldo final
	ClosingBalanceLine int          `json:"closing_balance_line"` // linha onde ele está
	ClosingBalanceDate string       `json:"closing_balance_date"` // AAAA-MM-DD ou ""
}

var importSchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"movements", "closing_balance", "closing_balance_line", "closing_balance_date"},
	"properties": map[string]any{
		"movements": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"line", "date", "amount", "kind", "description", "category_tag", "installment"},
				"properties": map[string]any{
					"line":         map[string]any{"type": "integer", "description": "o número da linha (o n de L<n>)"},
					"date":         map[string]any{"type": "string", "description": "AAAA-MM-DD"},
					"amount":       map[string]any{"type": "string", "description": "o valor como impresso na linha, sem sinal, ex.: 1.234,56"},
					"kind":         map[string]any{"type": "string", "enum": []string{"expense", "income"}},
					"description":  map[string]any{"type": "string"},
					"category_tag": map[string]any{"type": "string"},
					"installment":  map[string]any{"type": "string", "description": "a parcela como impressa, ex.: 3/10; vazio se não for parcela"},
				},
			},
		},
		"closing_balance":      map[string]any{"type": "string", "description": "o saldo final do extrato como impresso, com - se negativo; vazio se não estiver neste bloco"},
		"closing_balance_line": map[string]any{"type": "integer", "description": "a linha do saldo final; 0 se vazio"},
		"closing_balance_date": map[string]any{"type": "string", "description": "AAAA-MM-DD do saldo final; vazio se não souber"},
	},
}

// Categorize manda as linhas mascaradas para a IA (em blocos), confere cada movimento, tira os
// repetidos e grava tudo como uma importação pendente.
func (im *Importer) Categorize(ctx context.Context, key string) (ImportSummary, error) {
	d, err := im.Draft(key)
	if err != nil {
		return ImportSummary{}, err
	}
	if d.Account == nil {
		return ImportSummary{}, ErrImportNoAccount
	}
	system, err := im.prompt(ctx, *d.Account)
	if err != nil {
		return ImportSummary{}, err
	}

	lines := d.Statement.Lines
	got := map[int]importItem{}
	var closing *closingBalance
	for start := 0; start < len(lines); start += importChunkLines {
		end := min(start+importChunkLines, len(lines))
		var ex importExtraction
		err := im.ai.Structured(ctx, ai.Request{
			Purpose:         ai.PurposeImport,
			System:          system,
			User:            chunkPrompt(lines, start, end),
			SchemaName:      "extrato",
			Schema:          importSchema,
			MaxOutputTokens: importOutputTokens,
			Timeout:         importAITimeout,
		}, &ex)
		if err != nil {
			return ImportSummary{}, err
		}
		if c, ok := im.closingFrom(d, ex); ok {
			closing = &c // o último bloco que tem o saldo vence
		}
		for _, it := range ex.Movements {
			// só as linhas deste bloco (o contexto não conta) e cada linha uma vez
			if it.Line < lines[start].N || it.Line > lines[end-1].N {
				continue
			}
			if _, dup := got[it.Line]; !dup {
				got[it.Line] = it
			}
		}
	}

	rows, failed, err := im.validateItems(ctx, d, got)
	if err != nil {
		return ImportSummary{}, err
	}
	rows, dups, err := im.dedupe(ctx, d.Account.ID, rows)
	if err != nil {
		return ImportSummary{}, err
	}
	im.DropDraft(key)

	skipped := len(dups)
	sum := ImportSummary{AccountName: d.Account.Name, Skipped: skipped, FailedCount: len(failed), Failed: failed, Duplicates: dups}
	if len(rows) == 0 {
		return sum, nil
	}
	from, to := rows[0].day, rows[0].day
	params := make([]sqlcgen.CreateImportedTransactionParams, len(rows))
	for i, r := range rows {
		if r.day.Before(from) {
			from = r.day
		}
		if r.day.After(to) {
			to = r.day
		}
		h := r.hash
		params[i] = sqlcgen.CreateImportedTransactionParams{
			Kind: string(r.kind), AmountCents: r.cents, Description: r.desc, OccurredAt: r.day.Add(12 * time.Hour).UTC(),
			AccountID: d.Account.ID, CategoryID: r.categoryID, ImportLineHash: &h,
		}
	}
	var closingCents *int64
	var closingOn pgtype.Date
	if closing != nil && !d.Account.IsCard() {
		closingCents = &closing.cents
		day := closing.day
		if day.IsZero() || day.Before(from) {
			day = to
		}
		closingOn = pgtype.Date{Time: dateOnly(day), Valid: true}
	}
	imp, err := im.store.CreateImportWithTransactions(ctx, sqlcgen.CreateImportParams{
		ClosingBalanceCents: closingCents, ClosingBalanceOn: closingOn,
		AccountID: d.Account.ID, FileSha256: d.SHA256,
		PeriodFrom: pgtype.Date{Time: dateOnly(from), Valid: true}, PeriodTo: pgtype.Date{Time: dateOnly(to), Valid: true},
		LinesTotal: int32(len(d.Statement.Lines)), LinesSkipped: int32(skipped), LinesFailed: int32(len(failed)), //nolint:gosec // ≤ MaxLines
	}, params)
	if err != nil {
		return ImportSummary{}, err
	}
	im.mu.Lock()
	if len(failed) > 0 {
		im.failed[imp.ID] = failed
	}
	if len(dups) > 0 {
		for i := range dups {
			dups[i].row.accountID = d.Account.ID
		}
		im.dups[imp.ID] = dups
	}
	im.mu.Unlock()
	return im.Summary(ctx, imp.ID)
}

// importRow é um movimento conferido, pronto para gravar.
type importRow struct {
	line       statement.Line
	day        time.Time // meia-noite no fuso
	kind       Kind
	cents      int64
	desc       string
	categoryID *int64
	hash       string
	accountID  int64 // só nos repetidos guardados
	parcel     int   // número da parcela numa fatura (0 se não for)
}

// reSkipLine: linhas com valor que normalmente não são movimento (a IA as ignora com razão).
var reSkipLine = regexp.MustCompile(`(?i)saldo|total|limite|dispon[ií]vel|resumo|subtotal|rendimento previsto`)

// validateItems confere cada movimento da IA contra a linha original (ADR 0017 §4).
func (im *Importer) validateItems(ctx context.Context, d ImportDraft, got map[int]importItem) ([]importRow, []statement.Line, error) {
	today := dayStart(im.ledger.now(), im.loc)
	oldest := today.AddDate(0, 0, -MaxImportPastDays)
	var rows []importRow
	var failed []statement.Line
	for _, l := range d.Statement.Lines {
		it, ok := got[l.N]
		if !ok {
			// linha com valor que a IA deixou de fora e não parece saldo/total: avisa
			if len(amountsIn(l.Text)) > 0 && !reSkipLine.MatchString(l.Text) {
				failed = append(failed, l)
			}
			continue
		}
		kind := Kind(it.Kind)
		cents, okAmount := amountInLine(it.Amount, l.Text)
		day, errDate := time.ParseInLocation("2006-01-02", strings.TrimSpace(it.Date), im.loc)
		if (kind != KindExpense && kind != KindIncome) || !okAmount || errDate != nil || day.After(today) || day.Before(oldest) {
			failed = append(failed, l)
			continue
		}
		desc := lineDescription(l.Text)
		if desc == "" {
			desc = strings.Join(strings.Fields(it.Description), " ")
		}
		if r := []rune(desc); len(r) > MaxDescriptionLen {
			desc = string(r[:MaxDescriptionLen])
		}
		catID, err := im.categoryFor(ctx, kind, desc, d.Tag, strings.TrimPrefix(strings.TrimSpace(it.CategoryTag), "#"))
		if err != nil {
			return nil, nil, err
		}
		rows = append(rows, importRow{line: l, day: day, kind: kind, cents: cents, desc: desc, categoryID: catID,
			parcel: parcelIn(it.Installment, l.Text)})
	}
	if d.Account.IsCard() {
		shiftParcels(rows, *d.Account, im.loc)
	}

	// marca de cada linha: conta + dia + tipo + valor + descrição + ordem entre as iguais
	seen := map[string]int{}
	for i := range rows {
		r := &rows[i]
		base := fmt.Sprintf("%d|%s|%s|%d|%s", d.Account.ID, r.day.Format("2006-01-02"), r.kind, r.cents, RulePattern(r.desc))
		seen[base]++
		s := sha256.Sum256(fmt.Appendf(nil, "%s|%d", base, seen[base]))
		r.hash = hex.EncodeToString(s[:16])
	}
	return rows, failed, nil
}

// categoryFor: #tag da legenda (se existir para o tipo) → regra aprendida → IA → Outros.
func (im *Importer) categoryFor(ctx context.Context, kind Kind, desc, captionTag, suggested string) (*int64, error) {
	if captionTag != "" {
		cats, err := im.ledger.store.ListActiveCategories(ctx, string(kind))
		if err != nil {
			return nil, fmt.Errorf("app: categorias: %w", err)
		}
		if id, err := matchTag(cats, kind, captionTag); err == nil {
			return id, nil
		}
	}
	return im.ledger.categoryFor(ctx, kind, desc, "", suggested)
}

// dedupe tira as linhas que já estão no bot: a mesma marca de uma importação anterior, ou um
// lançamento do mesmo tipo, valor e dia com descrição parecida (cada um absorve uma linha só).
func (im *Importer) dedupe(ctx context.Context, accountID int64, rows []importRow) ([]importRow, []ImportDuplicate, error) {
	if len(rows) == 0 {
		return rows, nil, nil
	}
	hashes := make([]string, len(rows))
	for i, r := range rows {
		hashes[i] = r.hash
	}
	existing, err := im.store.ExistingImportLineHashes(ctx, sqlcgen.ExistingImportLineHashesParams{AccountID: accountID, Hashes: hashes})
	if err != nil {
		return nil, nil, fmt.Errorf("app: marcas de linha: %w", err)
	}
	known := map[string]bool{}
	for _, h := range existing {
		known[h] = true
	}

	used := map[int64]bool{}
	out := rows[:0]
	var dups []ImportDuplicate
	for _, r := range rows {
		if known[r.hash] {
			dups = append(dups, importDuplicate(r, false))
			continue
		}
		similar, err := im.ledger.store.FindSimilarTransactions(ctx, sqlcgen.FindSimilarTransactionsParams{
			Kind: string(r.kind), DayStart: r.day.UTC(), DayEnd: r.day.AddDate(0, 0, 1).UTC(), AmountCents: r.cents,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("app: procurando lançamento repetido: %w", err)
		}
		match := false
		for _, s := range similar {
			if !used[s.ID] && similarDescription(s.Description, r.desc) {
				used[s.ID], match = true, true
				break
			}
		}
		if !match {
			if match, err = im.knownTransfer(ctx, accountID, r, used); err != nil {
				return nil, nil, err
			}
		}
		if match {
			dups = append(dups, importDuplicate(r, true))
			continue
		}
		out = append(out, r)
	}
	return out, dups, nil
}

// Summary é o resumo de uma importação, com as linhas não entendidas se ainda estiverem na memória.
func (im *Importer) Summary(ctx context.Context, id int64) (ImportSummary, error) {
	imp, err := im.store.GetImport(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ImportSummary{}, ErrImportNotFound
	}
	if err != nil {
		return ImportSummary{}, fmt.Errorf("app: lendo importação: %w", err)
	}
	totals, err := im.store.ImportCategoryTotals(ctx, &id)
	if err != nil {
		return ImportSummary{}, fmt.Errorf("app: resumo da importação: %w", err)
	}
	s := ImportSummary{
		ID: imp.ID, Status: imp.Status, AccountName: imp.AccountName,
		From: localDate(imp.PeriodFrom, im.loc), To: localDate(imp.PeriodTo, im.loc),
		Skipped: int(imp.LinesSkipped), FailedCount: int(imp.LinesFailed), Closing: imp.ClosingBalanceCents,
	}
	if imp.ClosingBalanceOn.Valid {
		s.ClosingOn = localDate(imp.ClosingBalanceOn, im.loc)
	}
	for _, t := range totals {
		if Kind(t.Kind) == KindTransfer {
			s.Transfers += int(t.TxCount)
			s.TransferCts += t.TotalCents
			s.Count += int(t.TxCount)
			continue
		}
		c := ImportCategory{Kind: Kind(t.Kind), Name: t.CategoryName, Count: int(t.TxCount), Cents: t.TotalCents}
		s.Categories = append(s.Categories, c)
		s.Count += c.Count
		if c.Kind == KindIncome {
			s.IncomeCts += c.Cents
		} else {
			s.ExpenseCts += c.Cents
		}
	}
	if s.Status == "pending" {
		sugs, err := im.suggestTransfers(ctx, id, imp.AccountID)
		if err != nil {
			return ImportSummary{}, err
		}
		s.TransferHints = len(sugs)
	}
	im.mu.Lock()
	s.Failed = im.failed[id]
	s.Duplicates = slices.Clone(im.dups[id])
	im.mu.Unlock()
	return s, nil
}

// Confirm confirma a importação pendente inteira. Não dispara alerta de orçamento (ADR 0017 §6).
func (im *Importer) Confirm(ctx context.Context, id int64) (int64, error) {
	n, ok, err := im.store.ConfirmImport(ctx, id)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrImportNotPending
	}
	im.forgetFailed(id)
	return n, nil
}

// Cancel descarta a importação pendente.
func (im *Importer) Cancel(ctx context.Context, id int64) error {
	ok, err := im.store.CancelImport(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrImportNotPending
	}
	im.forgetFailed(id)
	return nil
}

// Undo desfaz uma importação confirmada: exclui o lote inteiro.
func (im *Importer) Undo(ctx context.Context, id int64) (int64, error) {
	n, ok, err := im.store.DeleteImport(ctx, id)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrImportNotUndoable
	}
	return n, nil
}

func (im *Importer) forgetFailed(id int64) {
	im.mu.Lock()
	delete(im.failed, id)
	delete(im.dups, id)
	im.mu.Unlock()
}

// ImportInfo é uma linha do /importacoes.
type ImportInfo struct {
	ID          int64
	Status      string
	AccountName string
	From, To    time.Time
	Count       int
	CreatedAt   time.Time
}

// Imports lista as importações ativas, mais recentes primeiro.
func (im *Importer) Imports(ctx context.Context) ([]ImportInfo, error) {
	rows, err := im.store.ListImports(ctx, 20)
	if err != nil {
		return nil, fmt.Errorf("app: listando importações: %w", err)
	}
	out := make([]ImportInfo, len(rows))
	for i, r := range rows {
		out[i] = ImportInfo{ID: r.ID, Status: r.Status, AccountName: r.AccountName, From: localDate(r.PeriodFrom, im.loc),
			To: localDate(r.PeriodTo, im.loc), Count: int(r.TxCount), CreatedAt: r.CreatedAt}
	}
	return out, nil
}

// ---- prompt ----

func (im *Importer) prompt(ctx context.Context, acc Account) (string, error) {
	now := im.ledger.now().In(im.loc)
	var b strings.Builder
	fmt.Fprintf(&b, `Você lê extratos bancários brasileiros. Hoje é %s.
O extrato é de %s. Cada linha vem como "L<n>: texto". Dados pessoais foram trocados por marcas como [pessoa], [você], [cpf], [conta], [cartão] e [n]: não tente adivinhá-los.

Devolva em movements um item por movimento de dinheiro, na ordem das linhas:
- line: o n da linha onde está o valor do movimento.
- date: AAAA-MM-DD. Se a linha não tiver data, use a data da linha de data mais próxima acima (extratos agrupados por dia). Se a data não tiver ano, use o ano do período do extrato; sem período, o ano mais recente que não deixe a data no futuro.
- amount: o valor exatamente como impresso na linha, sem sinal e sem "R$" (ex.: "1.234,56"). Não faça contas.
- kind: "expense" para saída de dinheiro (sinal de menos, "D", débito, compra, pagamento, Pix ou transferência enviada, tarifa, saque); "income" para entrada (crédito, "C", Pix ou transferência recebida, salário, estorno, rendimento creditado).
- description: curta (até 60 caracteres), o estabelecimento ou o que foi, sem data e sem valor. Mantenha as marcas como estão.
- category_tag: a tag de uma categoria da lista do mesmo tipo. Prefira a subcategoria mais específica; se nenhuma servir, "outros".

- installment: numa compra parcelada, a parcela como impressa ("3/10"); senão "".

Não devolva em movements: saldos (anterior, do dia, final, disponível), totais, limites, cabeçalhos, linhas só com data e linhas marcadas como contexto.

closing_balance: se o bloco tiver o saldo final da conta (o último "saldo" do período, não o saldo anterior nem o disponível com limite), o valor como impresso, com "-" na frente se for negativo; em closing_balance_line, a linha dele; em closing_balance_date, a data dele. Senão "", 0 e "".
`, now.Format("2006-01-02"), accountKindPT[acc.Type])
	if acc.IsCard() {
		b.WriteString(`É uma fatura de cartão de crédito: compras e tarifas são "expense"; estornos e créditos são "income"; "pagamento recebido" ou "pagamento da fatura" não é movimento (não devolva). Numa parcela ("3/10"), a data é a da linha. Fatura não tem saldo final: closing_balance vazio.
`)
	}
	for _, sec := range []struct {
		title string
		kind  Kind
	}{{"Categorias de despesa (expense)", KindExpense}, {"Categorias de receita (income)", KindIncome}} {
		cats, err := im.ledger.Categories(ctx, sec.kind)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\n%s, no formato tag: nome:\n", sec.title)
		for _, c := range cats {
			name := c.Name
			if c.Parent != "" {
				name = c.Parent + " > " + c.Name
			}
			fmt.Fprintf(&b, "- %s: %s\n", c.Tag, name)
		}
	}
	return b.String(), nil
}

// chunkPrompt: até importContextLines linhas anteriores como contexto e o bloco a importar.
func chunkPrompt(lines []statement.Line, start, end int) string {
	var b strings.Builder
	if start > 0 {
		b.WriteString("Contexto (não devolva estas linhas):\n")
		for _, l := range lines[max(0, start-importContextLines):start] {
			fmt.Fprintf(&b, "L%d: %s\n", l.N, l.Redacted)
		}
		b.WriteString("\nLinhas a importar:\n")
	}
	for _, l := range lines[start:end] {
		fmt.Fprintf(&b, "L%d: %s\n", l.N, l.Redacted)
	}
	return b.String()
}

// ---- conferência das linhas ----

var reAmountToken = regexp.MustCompile(`\d{1,3}(?:\.\d{3})+,\d{2}|\d+,\d{2}`)

// amountsIn devolve os valores escritos na linha, em centavos.
func amountsIn(text string) []int64 {
	var out []int64
	for _, tok := range reAmountToken.FindAllString(text, -1) {
		if c, err := money.Parse(tok); err == nil {
			out = append(out, c)
		}
	}
	return out
}

// amountInLine: o valor da IA, e se ele está escrito na linha original (barra valor inventado).
func amountInLine(amount, text string) (int64, bool) {
	a := strings.TrimSpace(amount)
	a = strings.TrimLeft(a, "+-−– ")
	a = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(a, "R$"), "r$"))
	cents, err := money.Parse(a)
	if err != nil || cents <= 0 {
		return 0, false
	}
	for _, c := range amountsIn(text) {
		if c == cents {
			return cents, true
		}
	}
	return 0, false
}

var (
	reDescDate   = regexp.MustCompile(`\b\d{1,2}/\d{1,2}(/\d{2,4})?\b|(?i)\b\d{1,2}\s*(de\s+)?(jan|fev|mar|abr|mai|jun|jul|ago|set|out|nov|dez)[a-zç]*\.?(\s+(de\s+)?\d{4})?\b`)
	reDescAmount = regexp.MustCompile(`[-+−–]?\s*(R\$\s*)?(\d{1,3}(\.\d{3})+,\d{2}|\d+,\d{2})(\s*[DC]\b)?`)
)

// lineDescription é a descrição gravada: a linha original (sem máscara, fica só no seu banco)
// sem datas e valores.
func lineDescription(text string) string {
	s := reDescDate.ReplaceAllString(text, " ")
	s = reDescAmount.ReplaceAllString(s, " ")
	s = strings.Trim(strings.Join(strings.Fields(s), " "), " -–—:|")
	return s
}

// ---- datas ----

func dayStart(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

func dateOnly(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
}

func localDate(d pgtype.Date, loc *time.Location) time.Time {
	if !d.Valid {
		return time.Time{}
	}
	return time.Date(d.Time.Year(), d.Time.Month(), d.Time.Day(), 0, 0, 0, 0, loc)
}
