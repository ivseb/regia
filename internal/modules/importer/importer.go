// Package importer porta in Regia i progetti che un'azienda ha in Jira, YouTrack o in un
// foglio di calcolo: procedura guidata in passi (caricamento o connessione, analisi,
// mappatura salvabile come profilo, anteprima senza salvare, esecuzione in background a
// lotti, report e annullamento). docs/import.md spiega cosa si porta e cosa no.
//
// Clean-room: si leggono solo i formati di export pubblici e documentati (CSV di Jira e di
// YouTrack, le loro API REST con il token dell'utente, in sola lettura); i parser sono
// scritti da zero.
//
// Gli elementi importati sono elementi del motore come gli altri (tipi epic, story, task,
// bug e sprint del work management), scritti in blocco: senza passaggi di fase né regole
// (la storia degli stati dell'origine non si ricostruisce), con la chiave d'origine nel
// campo «origine» e in import_origins, così un secondo import aggiorna invece di duplicare.
package importer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/collab"
	"regia/internal/modules/importer/internal/importsql"
	"regia/internal/platform/db"
)

// Target è il valore di import_profiles.target e import_runs.target per questo import.
const Target = "work_items"

// Sorgenti.
const (
	SourceJiraCSV     = "jira_csv"
	SourceYouTrackCSV = "youtrack_csv"
	SourceCSV         = "csv"
	SourceJiraAPI     = "jira_api"
	SourceYouTrackAPI = "youtrack_api"
)

var sourceSystem = map[string]string{SourceJiraCSV: "jira", SourceYouTrackCSV: "youtrack", SourceCSV: "csv", SourceJiraAPI: "jira", SourceYouTrackAPI: "youtrack"}

// staleAfter: un'esecuzione senza segni di vita da così tanto è interrotta (riavvio del server).
const staleAfter = 3 * time.Minute

// Options configura il servizio.
type Options struct {
	DB     *db.DB
	Engine *engine.Service
	// Files è l'archivio degli allegati (nil = allegati dell'API solo come link).
	Files *collab.FileStore
	// MaxAttachment è il limite di un allegato scaricato dall'API.
	MaxAttachment int64
	// AllowPrivate permette i connettori verso indirizzi interni (sviluppo, server on-premise).
	AllowPrivate bool
	Log          *slog.Logger
}

// Service gestisce gli import. Le esecuzioni girano in goroutine con un contesto proprio,
// chiuso da Close allo spegnimento.
type Service struct {
	db           *db.DB
	eng          *engine.Service
	files        *collab.FileStore
	maxAtt       int64
	allowPrivate bool
	log          *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu sync.Mutex
	// tokens: i token delle API restano solo in memoria, per esecuzione (mai nel database).
	tokens map[string]apiCreds
	// batch: dimensione dei lotti (i test la riducono).
	batch int
}

type apiCreds struct {
	conn    Connection
	expires time.Time
}

// New avvia il servizio con il suo contesto di lavoro in background; allegati di default fino a 25 MiB.
// Close ferma il lavoro in background.
func New(o Options) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.MaxAttachment <= 0 {
		o.MaxAttachment = 25 << 20
	}
	return &Service{db: o.DB, eng: o.Engine, files: o.Files, maxAtt: o.MaxAttachment, allowPrivate: o.AllowPrivate, log: o.Log,
		ctx: ctx, cancel: cancel, tokens: map[string]apiCreds{}, batch: 1000}
}

// Close ferma le esecuzioni in corso (restano «interrotte» e si riprendono) e aspetta.
func (s *Service) Close() {
	s.cancel()
	s.wg.Wait()
}

// SetBatchSize cambia la dimensione dei lotti (test).
func (s *Service) SetBatchSize(n int) {
	if n > 0 {
		s.batch = n
	}
}

// Wait aspetta la fine delle esecuzioni in background (test).
func (s *Service) Wait() { s.wg.Wait() }

// requireAdmin: l'import crea spazi, campi e membri, quindi serve l'amministratore.
func requireAdmin(a engine.Actor) error {
	if a.Has("tenant.admin") {
		return nil
	}
	return engine.ErrForbidden
}

// admin è l'attore con cui l'import chiama le funzioni dei moduli (campi, team, spazi):
// il permesso l'ha già verificato requireAdmin.
func admin(a engine.Actor) engine.Actor {
	a.Permissions = []string{"*"}
	return a
}

// Progress è l'avanzamento di un'esecuzione in background.
type Progress struct {
	Phase   string `json:"phase,omitempty"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Message string `json:"message,omitempty"`
}

// Run è un'esecuzione dell'import, dal caricamento al report.
type Run struct {
	ID          string     `json:"id"`
	Source      string     `json:"source"`
	System      string     `json:"system"`
	FileName    string     `json:"file_name"`
	Status      string     `json:"status"` // validating | pending | preview | running | done | failed | rolled_back
	ProfileID   *string    `json:"profile_id"`
	Profile     *string    `json:"profile"`
	RowsTotal   int        `json:"rows_total"`
	RowsOK      int        `json:"rows_ok"`
	RowsError   int        `json:"rows_error"`
	Analysis    *Analysis  `json:"analysis,omitempty"`
	Mapping     *Mapping   `json:"mapping,omitempty"`
	Progress    Progress   `json:"progress"`
	Report      *Report    `json:"report,omitempty"`
	Errors      []RowError `json:"errors"`
	SpaceID     *string    `json:"space_id"`
	SpaceKey    *string    `json:"space_key"`
	CreatedBy   *string    `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	StartedAt   *time.Time `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`
	HeartbeatAt *time.Time `json:"heartbeat_at"`
	// Interrupted: in esecuzione ma ferma da minuti (server riavviato): si può riprendere.
	Interrupted bool `json:"interrupted"`
	// NeedsToken: origine API senza token in memoria (dopo un riavvio va inserito di nuovo).
	NeedsToken bool `json:"needs_token"`
}

// scanRun costruisce l'esecuzione dalla riga letta. Con full si includono analisi, mappatura ed errori.
func (s *Service) scanRun(row importsql.GetImportRunRow, full bool) Run {
	x := Run{ID: row.ID, Source: row.Source, FileName: row.FileName, Status: row.Status, ProfileID: row.ProfileID, Profile: row.ProfileName,
		RowsTotal: int(row.RowsTotal), RowsOK: int(row.RowsOk), RowsError: int(row.RowsError), SpaceID: row.SpaceID, SpaceKey: row.SpaceKey,
		CreatedBy: row.CreatedByName, CreatedAt: row.CreatedAt, StartedAt: row.StartedAt, FinishedAt: row.FinishedAt, HeartbeatAt: row.HeartbeatAt}
	x.System = sourceSystem[x.Source]
	_ = json.Unmarshal(row.Progress, &x.Progress)
	if len(row.Report) > 0 {
		x.Report = &Report{}
		_ = json.Unmarshal(row.Report, x.Report)
	}
	x.Errors = []RowError{}
	if full {
		if len(row.Analysis) > 0 {
			x.Analysis = &Analysis{}
			_ = json.Unmarshal(row.Analysis, x.Analysis)
		}
		if len(row.Mapping) > 0 {
			x.Mapping = &Mapping{}
			_ = json.Unmarshal(row.Mapping, x.Mapping)
		}
		if len(row.Errors) > 0 {
			_ = json.Unmarshal(row.Errors, &x.Errors)
		}
	}
	if x.Status == "running" && (x.HeartbeatAt == nil || time.Since(*x.HeartbeatAt) > staleAfter) {
		x.Interrupted = true
	}
	if strings.HasSuffix(x.Source, "_api") && (x.Status == "pending" || x.Status == "preview" || x.Interrupted || x.Status == "failed") {
		s.mu.Lock()
		c, ok := s.tokens[x.ID]
		s.mu.Unlock()
		x.NeedsToken = !ok || time.Now().After(c.expires)
	}
	return x
}

// Runs elenca le ultime esecuzioni (senza analisi ed errori).
func (s *Service) Runs(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Run, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	rows, err := importsql.New(tx).ListImportRuns(ctx, Target)
	if err != nil {
		return nil, err
	}
	out := make([]Run, len(rows))
	for i, r := range rows {
		out[i] = s.scanRun(importsql.GetImportRunRow(r), false)
	}
	return out, nil
}

// GetRun restituisce un'esecuzione con analisi, mappatura, errori e report.
func (s *Service) GetRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Run, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	return s.run(ctx, tx, id)
}

func (s *Service) run(ctx context.Context, tx pgx.Tx, id string) (*Run, error) {
	if !engine.IsUUID(strings.ToLower(id)) {
		return nil, engine.ErrNotFound
	}
	row, err := importsql.New(tx).GetImportRun(ctx, importsql.GetImportRunParams{ID: strings.ToLower(id), Target: Target})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	run := s.scanRun(row, true)
	return &run, nil
}

// lockRun blocca la riga dell'esecuzione e ne restituisce stato e sorgente.
func lockRun(ctx context.Context, tx pgx.Tx, id string) (status, source string, heartbeat *time.Time, err error) {
	if !engine.IsUUID(strings.ToLower(id)) {
		return "", "", nil, engine.ErrNotFound
	}
	row, err := importsql.New(tx).LockImportRun(ctx, importsql.LockImportRunParams{ID: strings.ToLower(id), Target: Target})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil, engine.ErrNotFound
	}
	return row.Status, row.Source, row.HeartbeatAt, err
}

func jsonb(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("null")
	}
	return b
}
