package importer

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/importer/internal/importsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Profili di mappatura (import_profiles, target work_items)

// Profile è una mappatura salvata con un nome, da riusare in un altro import dello stesso tipo di origine.
type Profile struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Source    string    `json:"source"`
	Mapping   Mapping   `json:"mapping"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Profiles elenca i profili di mappatura salvati; solo per chi amministra.
func (s *Service) Profiles(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Profile, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	rows, err := importsql.New(tx).ListImportProfiles(ctx, Target)
	if err != nil {
		return nil, err
	}
	out := make([]Profile, len(rows))
	for i, r := range rows {
		out[i] = Profile{ID: r.ID, Name: r.Name, Source: r.Source, UpdatedAt: r.UpdatedAt}
		if err := json.Unmarshal(r.Mapping, &out[i].Mapping); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ProfileInput salva la mappatura di un'esecuzione (o una indicata) come profilo.
type ProfileInput struct {
	Name    string   `json:"name"`
	RunID   string   `json:"run_id"`
	Mapping *Mapping `json:"mapping"`
}

// SaveProfile crea (id vuoto) o aggiorna un profilo dalla mappatura indicata o da quella
// dell'esecuzione in.RunID, senza le date degli sprint di quell'export. Nome obbligatorio e unico
// (altrimenti errore di duplicato); solo per chi amministra. Restituisce il profilo salvato.
func (s *Service) SaveProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ProfileInput) (*Profile, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 120 {
		return nil, engine.TooLong("name", 120, "serve un nome (al massimo 120 caratteri)")
	}
	m := in.Mapping
	source := ""
	if in.RunID != "" {
		r, err := s.run(ctx, tx, in.RunID)
		if err != nil {
			return nil, err
		}
		if m == nil {
			m = r.Mapping
		}
		source = r.Source
	}
	if m == nil {
		return nil, engine.Required("mapping", "manca la mappatura")
	}
	// Nel profilo non vanno le date degli sprint di questo export.
	clean := *m
	clean.Sprints = nil
	opts := jsonb(map[string]string{"source": source})
	if id == "" {
		id = db.NewID()
		if err := importsql.New(tx).InsertImportProfile(ctx, importsql.InsertImportProfileParams{ID: id, Name: name, Target: Target,
			Mapping: jsonb(clean), Options: opts, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			if strings.Contains(err.Error(), "import_profiles_name_uq") {
				return nil, engine.Duplicate("name", "esiste già un profilo con questo nome")
			}
			return nil, err
		}
	} else {
		n, err := importsql.New(tx).UpdateImportProfile(ctx, importsql.UpdateImportProfileParams{ID: id, Name: name, Mapping: jsonb(clean), Options: opts, Target: Target})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, engine.ErrNotFound
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "import.profile", EntityType: "import_profile", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	list, err := s.Profiles(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// DeleteProfile elimina un profilo; ErrNotFound se non esiste. Solo per chi amministra.
func (s *Service) DeleteProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	n, err := importsql.New(tx).DeleteImportProfile(ctx, importsql.DeleteImportProfileParams{ID: id, Target: Target})
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return nil
}

// ApplyProfile applica un profilo all'esecuzione: le voci del profilo prendono il posto di
// quelle proposte, il resto (persone nuove, stati nuovi) resta come proposto.
func (s *Service) ApplyProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID, profileID string) (*MappingResult, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	r, err := s.run(ctx, tx, runID)
	if err != nil {
		return nil, err
	}
	if r.Analysis == nil {
		return nil, engine.InvalidCode("validation.importer.analysis_not_ready", "status", "l'analisi non è ancora pronta")
	}
	list, err := s.Profiles(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var prof *Profile
	for i := range list {
		if list[i].ID == profileID {
			prof = &list[i]
		}
	}
	if prof == nil {
		return nil, engine.ErrNotFound
	}
	base, err := suggest(ctx, tx, r.Analysis)
	if err != nil {
		return nil, err
	}
	overlayProfile(base, prof.Mapping, len(r.Analysis.Header))
	if err := importsql.New(tx).SetRunProfile(ctx, importsql.SetRunProfileParams{ID: r.ID, ProfileID: prof.ID}); err != nil {
		return nil, err
	}
	return s.SaveMapping(ctx, tx, actor, r.ID, *base)
}

// overlayProfile sovrappone le voci del profilo alla mappatura proposta, solo dove esiste già una voce da sostituire.
func overlayProfile(base *Mapping, pm Mapping, headerLen int) {
	if len(pm.Columns) == headerLen && len(pm.Columns) > 0 {
		base.Columns = pm.Columns
	}
	if pm.DateFormat != "" {
		base.DateFormat = pm.DateFormat
	}
	if pm.Timezone != "" {
		base.Timezone = pm.Timezone
	}
	if pm.Space.Mode != "" {
		base.Space = pm.Space
	}
	for k, v := range pm.Types {
		if _, ok := base.Types[k]; ok {
			base.Types[k] = v
		}
	}
	for t, states := range pm.States {
		if base.States[t] == nil {
			base.States[t] = map[string]string{}
		}
		for k, v := range states {
			base.States[t][k] = v
		}
	}
	for k, v := range pm.Users {
		if _, ok := base.Users[k]; ok {
			base.Users[k] = v
		}
	}
	for k, v := range pm.Fields {
		if _, ok := base.Fields[k]; ok {
			base.Fields[k] = v
		}
	}
	if pm.Priority.Field != "" {
		base.Priority.Field = pm.Priority.Field
		for k, v := range pm.Priority.Values {
			base.Priority.Values[k] = v
		}
	}
	if pm.Labels.Mode != "" {
		base.Labels = pm.Labels
	}
	for k, v := range pm.Links {
		base.Links[k] = v
	}
	base.Include = pm.Include
}
