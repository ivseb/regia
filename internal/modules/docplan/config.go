package docplan

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/docplan/internal/docplansql"
	"regia/internal/modules/knowledge"
	"regia/internal/platform/audit"
)

// Configurazione del piano documentale (migrazione 0311): righe e impostazioni del tenant. Si legge con element.read
// (chi vuole sapere cosa serve a un progetto), si scrive con tenant.admin. Si esporta e si importa come JSON.

// Format identifica il pacchetto JSON del piano documentale.
const Format = "regia.document-plan/v1"

const maxRows = 200

var keyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Row è una riga del piano: un documento richiesto a certe condizioni.
type Row struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Condition: linguaggio delle regole sui fatti del progetto («project_size: Grande oppure project_size: Media»); vuota = sempre.
	Condition string `json:"condition"`
	// Phase: nome della fase del piano entro cui il documento serve; vuoto = nessuna.
	Phase string `json:"phase"`
	// Autore, revisore e approvatore: un ruolo del progetto (chiave) oppure un gruppo (nome). L'approvatore è facoltativo.
	AuthorRole    string `json:"author_role"`
	AuthorGroup   string `json:"author_group"`
	ReviewerRole  string `json:"reviewer_role"`
	ApproverRole  string `json:"approver_role"`
	ApproverGroup string `json:"approver_group"`
	// Template: chiave del modello di pagina (kb_templates); vuoto = pagina bianca.
	Template string `json:"template"`
	// Source: da dove viene l'obbligo (testo libero).
	Source   string `json:"source"`
	Archived bool   `json:"archived"`
}

// Settings sono le impostazioni del piano documentale.
type Settings struct {
	SpaceKey string `json:"space_key"` // spazio dove nascono le pagine; vuoto = il primo spazio di documentazione
	GateMode string `json:"gate_mode"` // block | warn
}

// Package è il contenuto che si legge, si scrive, si esporta e si importa.
type Package struct {
	Format   string    `json:"format,omitempty"`
	Rows     []Row     `json:"rows"`
	Settings *Settings `json:"settings,omitempty"`
	CanEdit  bool      `json:"can_edit,omitempty"`
	// Version: la versione in vigore (0 finché il piano non è mai stato salvato da qui).
	Version int `json:"version"`
	// RestoredFrom: salvando, la versione da cui si è partiti con «Torna a questa versione» (finisce nell'audit).
	RestoredFrom int `json:"restored_from,omitempty"`
}

// loadRows legge le righe nell'ordine del piano (le archiviate solo se all).
func (s *Service) loadRows(ctx context.Context, tx pgx.Tx, all bool) ([]Row, error) {
	list, err := docplansql.New(tx).PlanRows(ctx, all)
	if err != nil {
		return nil, err
	}
	out := make([]Row, 0, len(list))
	for _, r := range list {
		out = append(out, Row(r))
	}
	return out, nil
}

func (s *Service) loadSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	st := Settings{GateMode: GateBlock}
	r, err := docplansql.New(tx).PlanSettings(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return st, err
	}
	if err == nil {
		st.SpaceKey, st.GateMode = r.SpaceKey, r.GateMode
	}
	return st, nil
}

// Config restituisce righe (anche archiviate) e impostazioni.
func (s *Service) Config(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Package, error) {
	// La configurazione non è lavoro di un'unità: la legge chi legge gli elementi anche solo di alcune unità.
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	rows, err := s.loadRows(ctx, tx, true)
	if err != nil {
		return nil, err
	}
	st, err := s.loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	ver, err := s.currentVersion(ctx, tx)
	if err != nil {
		return nil, err
	}
	return &Package{Format: Format, Rows: rows, Settings: &st, CanEdit: actor.Has("tenant.admin"), Version: ver}, nil
}

// Save sostituisce il piano con quello indicato: le righe elencate si creano o si aggiornano, quelle che mancano si
// archiviano (i documenti già nati restano). L'ordine è quello dell'elenco. Se le impostazioni mancano restano
// quelle di prima. Poi si ricalcola il piano dei progetti già esistenti? No: serve «Ricalcola» sul progetto, o il
// prossimo cambio di un dato, per non muovere tutti i progetti in un colpo solo.
func (s *Service) Save(ctx context.Context, tx pgx.Tx, actor engine.Actor, in Package) (*Package, error) {
	if !actor.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	if in.Format != "" && in.Format != Format {
		return nil, engine.InvalidCode("validation.docplan.format", "format", "formato del pacchetto non riconosciuto (regia.document-plan/v1)")
	}
	if len(in.Rows) > maxRows {
		// I parametri di traduzione degli errori sono dati liberi del motore (engine.InvalidParams): restano mappe.
		return nil, engine.InvalidParams("validation.docplan.too_many", "rows", map[string]any{"max": maxRows}, "al massimo %d righe", maxRows)
	}
	if err := s.validateRows(ctx, tx, in.Rows); err != nil {
		return nil, err
	}
	before, err := s.state(ctx, tx)
	if err != nil {
		return nil, err
	}
	if in.Settings != nil {
		if err := s.saveSettings(ctx, tx, in.Settings); err != nil {
			return nil, err
		}
	}
	q := docplansql.New(tx)
	keys, err := saveRows(ctx, q, in.Rows)
	if err != nil {
		return nil, err
	}
	archived, err := q.ArchiveMissingRows(ctx, keys)
	if err != nil {
		return nil, err
	}
	after, err := s.state(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := s.recordVersion(ctx, tx, actor, before, after, in.RestoredFrom); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "docplan.config", EntityType: "document_plan",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		configAudit{Rows: len(in.Rows), ArchivedMissing: archived, RestoredFromVersion: max(in.RestoredFrom, 0)}); err != nil {
		return nil, err
	}
	return s.Config(ctx, tx, actor)
}

// validateRows controlla ogni riga del pacchetto e che le chiavi non si ripetano.
func (s *Service) validateRows(ctx context.Context, tx pgx.Tx, rows []Row) error {
	seen := map[string]bool{}
	for i := range rows {
		r := &rows[i]
		if err := s.validateRow(ctx, tx, r); err != nil {
			return err
		}
		if seen[r.Key] {
			return engine.Duplicate("rows", "la chiave «%s» c'è due volte", r.Key)
		}
		seen[r.Key] = true
	}
	return nil
}

// saveSettings normalizza e controlla le impostazioni del pacchetto prima di scriverle.
func (s *Service) saveSettings(ctx context.Context, tx pgx.Tx, st *Settings) error {
	if st.GateMode == "" {
		st.GateMode = GateBlock
	}
	if st.GateMode != GateBlock && st.GateMode != GateWarn {
		return engine.InvalidValue("gate_mode", "modalità del cancello non ammessa (block, warn)")
	}
	st.SpaceKey = strings.ToUpper(strings.TrimSpace(st.SpaceKey))
	if st.SpaceKey != "" {
		ok, err := s.kb.SpaceExists(ctx, tx, st.SpaceKey)
		if err != nil {
			return err
		}
		if !ok {
			return engine.InvalidCode("validation.docplan.space", "space_key", "lo spazio di documentazione indicato non esiste")
		}
	}
	return docplansql.New(tx).SaveSettings(ctx, docplansql.SaveSettingsParams{SpaceKey: st.SpaceKey, GateMode: st.GateMode})
}

// saveRows scrive le righe nell'ordine dell'elenco e restituisce le loro chiavi.
func saveRows(ctx context.Context, q *docplansql.Queries, rows []Row) ([]string, error) {
	keys := make([]string, 0, len(rows))
	for i, r := range rows {
		// Le righe sono al più maxRows (200): l'ordinale sta in 32 bit.
		if err := q.SaveRow(ctx, docplansql.SaveRowParams{Key: r.Key, Name: r.Name, Condition: r.Condition, PhaseName: r.Phase, AuthorRole: r.AuthorRole,
			AuthorGroup: r.AuthorGroup, ReviewerRole: r.ReviewerRole, ApproverRole: r.ApproverRole, ApproverGroup: r.ApproverGroup, TemplateKey: r.Template,
			Source: r.Source, Ordinal: int32(i), Archived: r.Archived}); err != nil {
			return nil, err
		}
		keys = append(keys, r.Key)
	}
	return keys, nil
}

// configAudit è il dato registrato al salvataggio del piano.
type configAudit struct {
	Rows                int   `json:"rows"`
	ArchivedMissing     int64 `json:"archived_missing"`
	RestoredFromVersion int   `json:"restored_from_version,omitempty"`
}

// validateRow normalizza e controlla una riga. I parametri di traduzione degli errori sono dati liberi del motore
// (engine.InvalidParams): restano mappe.
func (s *Service) validateRow(ctx context.Context, tx pgx.Tx, r *Row) error {
	r.Key = strings.TrimSpace(strings.ToLower(r.Key))
	r.Name = strings.TrimSpace(r.Name)
	r.Condition = strings.TrimSpace(r.Condition)
	r.Phase = strings.TrimSpace(r.Phase)
	r.AuthorGroup, r.ApproverGroup = strings.TrimSpace(r.AuthorGroup), strings.TrimSpace(r.ApproverGroup)
	r.Template = strings.TrimSpace(r.Template)
	r.Source = strings.TrimSpace(r.Source)
	if !keyRe.MatchString(r.Key) {
		return engine.InvalidCode("validation.docplan.key_format", "key", "chiave della riga: minuscole, cifre e _, iniziando con una lettera")
	}
	if r.Name == "" {
		return engine.Required("name", "il nome del documento è obbligatorio")
	}
	if len([]rune(r.Name)) > 200 || len([]rune(r.Phase)) > 200 || len([]rune(r.Condition)) > 2000 || len([]rune(r.Source)) > 500 {
		return engine.TooLong("name", 200, "un testo della riga è troppo lungo")
	}
	if r.Condition != "" {
		if _, err := engine.ParseCondition(r.Condition); err != nil {
			return engine.InvalidParams("validation.docplan.condition", "condition", map[string]any{"key": r.Key, "error": err.Error()},
				"la condizione della riga «%s» non è valida: %v", r.Key, err)
		}
	}
	for _, list := range []string{r.AuthorRole, r.ReviewerRole, r.ApproverRole} {
		// Un elenco separato da virgola è un ripiego tra ruoli (roleHolders): ognuno deve esistere.
		for _, role := range splitRoles(list) {
			ok, err := docplansql.New(tx).RoleOnObjectsExists(ctx, role)
			if err != nil {
				return err
			}
			if !ok {
				return engine.InvalidParams("validation.docplan.role", "rows", map[string]any{"key": r.Key, "role": role}, "la riga «%s» cita il ruolo «%s», che non esiste", r.Key, role)
			}
		}
	}
	for _, g := range []string{r.AuthorGroup, r.ApproverGroup} {
		if g == "" {
			continue
		}
		ok, err := docplansql.New(tx).GroupExists(ctx, g)
		if err != nil {
			return err
		}
		if !ok {
			return engine.InvalidParams("validation.docplan.group", "rows", map[string]any{"key": r.Key, "group": g}, "la riga «%s» cita il gruppo «%s», che non esiste", r.Key, g)
		}
	}
	if r.Template != "" {
		ok, err := s.kb.TemplateExists(ctx, tx, r.Template)
		if err != nil {
			return err
		}
		if !ok {
			return engine.InvalidParams("validation.docplan.template", "rows", map[string]any{"key": r.Key, "template": r.Template}, "la riga «%s» cita il modello «%s», che non esiste", r.Key, r.Template)
		}
	}
	return nil
}

// EnsureSpace crea uno spazio di documentazione se l'organizzazione non ne ha nessuno: le pagine dei documenti
// nascono nel primo spazio di documentazione, e senza spazio il piano non crea documenti. Dice se l'ha creato.
func (s *Service) EnsureSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, name string) (bool, error) {
	has, err := docplansql.New(tx).HasKnowledgeSpace(ctx)
	if err != nil {
		return false, err
	}
	if has {
		return false, nil
	}
	desc := "Le pagine dei documenti richiesti dal piano documentale."
	if _, err := s.kb.CreateSpace(ctx, tx, actor, knowledge.SpaceInput{Key: key, Name: &name, Description: &desc}); err != nil {
		return false, err
	}
	return true, nil
}
