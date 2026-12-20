package docplan

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	rows, err := tx.Query(ctx, `select r.key, r.name, r.condition, r.phase_name, r.author_role, coalesce(ag.name, ''), r.reviewer_role,
			r.approver_role, coalesce(pg.name, ''), r.template_key, r.source, r.archived
		from document_plan_rows r
		left join groups ag on ag.tenant_id = r.tenant_id and ag.id = r.author_group_id
		left join groups pg on pg.tenant_id = r.tenant_id and pg.id = r.approver_group_id
		where ($1 or not r.archived) order by r.ordinal, r.name, r.key`, all)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Row])
	if out == nil {
		out = []Row{}
	}
	return out, err
}

func (s *Service) loadSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	st := Settings{GateMode: GateBlock}
	err := tx.QueryRow(ctx, `select space_key, gate_mode from document_plan_settings`).Scan(&st.SpaceKey, &st.GateMode)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return st, err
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
		return nil, engine.InvalidParams("validation.docplan.too_many", "rows", map[string]any{"max": maxRows}, "al massimo %d righe", maxRows)
	}
	seen := map[string]bool{}
	for i := range in.Rows {
		r := &in.Rows[i]
		if err := s.validateRow(ctx, tx, r); err != nil {
			return nil, err
		}
		if seen[r.Key] {
			return nil, engine.Duplicate("rows", "la chiave «%s» c'è due volte", r.Key)
		}
		seen[r.Key] = true
	}
	before, err := s.state(ctx, tx)
	if err != nil {
		return nil, err
	}
	if in.Settings != nil {
		if in.Settings.GateMode == "" {
			in.Settings.GateMode = GateBlock
		}
		if in.Settings.GateMode != GateBlock && in.Settings.GateMode != GateWarn {
			return nil, engine.InvalidValue("gate_mode", "modalità del cancello non ammessa (block, warn)")
		}
		in.Settings.SpaceKey = strings.ToUpper(strings.TrimSpace(in.Settings.SpaceKey))
		if in.Settings.SpaceKey != "" {
			ok, err := s.kb.SpaceExists(ctx, tx, in.Settings.SpaceKey)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.InvalidCode("validation.docplan.space", "space_key", "lo spazio di documentazione indicato non esiste")
			}
		}
		if _, err := tx.Exec(ctx, `insert into document_plan_settings (tenant_id, space_key, gate_mode) values (app_tenant(), $1, $2)
			on conflict (tenant_id) do update set space_key = excluded.space_key, gate_mode = excluded.gate_mode`,
			in.Settings.SpaceKey, in.Settings.GateMode); err != nil {
			return nil, err
		}
	}
	for i, r := range in.Rows {
		if _, err := tx.Exec(ctx, `insert into document_plan_rows (tenant_id, key, name, condition, phase_name, author_role, author_group_id,
				reviewer_role, approver_role, approver_group_id, template_key, source, ordinal, archived)
			values (app_tenant(), $1, $2, $3, $4, $5, (select id from groups where name = nullif($6, '')), $7, $8,
				(select id from groups where name = nullif($9, '')), $10, $11, $12, $13)
			on conflict (tenant_id, key) do update set name = excluded.name, condition = excluded.condition, phase_name = excluded.phase_name,
				author_role = excluded.author_role, author_group_id = excluded.author_group_id, reviewer_role = excluded.reviewer_role,
				approver_role = excluded.approver_role, approver_group_id = excluded.approver_group_id, template_key = excluded.template_key,
				source = excluded.source, ordinal = excluded.ordinal, archived = excluded.archived`,
			r.Key, r.Name, r.Condition, r.Phase, r.AuthorRole, r.AuthorGroup, r.ReviewerRole, r.ApproverRole, r.ApproverGroup,
			r.Template, r.Source, i, r.Archived); err != nil {
			return nil, err
		}
	}
	keys := make([]string, 0, len(in.Rows))
	for _, r := range in.Rows {
		keys = append(keys, r.Key)
	}
	tag, err := tx.Exec(ctx, `update document_plan_rows set archived = true where not archived and not (key = any($1))`, keys)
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
	payload := map[string]any{"rows": len(in.Rows), "archived_missing": tag.RowsAffected()}
	if in.RestoredFrom > 0 {
		payload["restored_from_version"] = in.RestoredFrom
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "docplan.config", EntityType: "document_plan",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return nil, err
	}
	return s.Config(ctx, tx, actor)
}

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
			var ok bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from roles where key = $1 and 'object' = any(scopes))`, role).Scan(&ok); err != nil {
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
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from groups where name = $1)`, g).Scan(&ok); err != nil {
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
	var has bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from spaces where kind = 'knowledge' and not archived)`).Scan(&has); err != nil {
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
