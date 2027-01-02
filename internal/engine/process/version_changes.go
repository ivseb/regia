package process

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/fields"
	"regia/internal/engine/internal/processsql"
)

// VersionChanges è ciò che entra in vigore insieme a una versione del processo. Percorso, dati e
// legami di un elemento si modificano nello stesso pannello e valgono dallo stesso momento: se
// entrassero in vigore separati, per un po' un dato citerebbe una fase che non c'è ancora.
type VersionChanges struct {
	// PhaseMap: fasi rinominate, o tolte con la fase che ne prende il posto (nome di prima → di dopo).
	PhaseMap map[string]string `json:"phase_map,omitempty"`
	Fields   []FieldChange     `json:"fields,omitempty"`
	// Locks: fino a quale fase si modificano i dati di base del tipo ("" = sempre).
	Locks map[string]string `json:"locks,omitempty"`
	// Corrections: con quali ruoli si corregge sul posto un dato bloccato (nessuno = si torna indietro di fase).
	Corrections map[string][]string `json:"corrections,omitempty"`
	Links       []core.LinkSetting  `json:"links,omitempty"`
	// Reviews: tempi e persone delle valutazioni che il percorso apre.
	Reviews []core.ReviewSetting `json:"reviews,omitempty"`
}

// FieldChange cambia un campo personalizzato del tipo: ne crea uno (New), ne cambia le regole o lo toglie dal tipo.
type FieldChange struct {
	Key    string             `json:"key"`
	New    *fields.FieldInput `json:"new,omitempty"`
	Name   *string            `json:"name,omitempty"`
	Remove bool               `json:"remove,omitempty"`
	Rules  *fields.AssocInput `json:"rules,omitempty"`
}

func (c VersionChanges) empty() bool {
	return len(c.PhaseMap) == 0 && len(c.Fields) == 0 && len(c.Locks) == 0 && len(c.Corrections) == 0 && len(c.Links) == 0 &&
		len(c.Reviews) == 0
}

// phases è la mappa con le chiavi in minuscolo e senza le voci che non cambiano nulla.
func (c VersionChanges) phases() map[string]string {
	out := map[string]string{}
	for from, to := range c.PhaseMap {
		if from, to = strings.TrimSpace(from), strings.TrimSpace(to); from != "" && to != "" && from != to {
			out[strings.ToLower(from)] = to
		}
	}
	return out
}

// adds dice se tra le modifiche c'è un campo nuovo con questa chiave.
func (c VersionChanges) adds(key string) bool {
	return slices.ContainsFunc(c.Fields, func(f FieldChange) bool { return f.New != nil && f.New.Key != nil && *f.New.Key == key })
}

// draftChanges legge le modifiche che accompagnano una versione.
func draftChanges(ctx context.Context, tx pgx.Tx, versionID string) (VersionChanges, error) {
	var c VersionChanges
	raw, err := processsql.New(tx).DraftChanges(ctx, versionID)
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(raw, &c)
}

// requireChanges controlla che chi salva possa fare ognuna delle modifiche. Il controllo sta qui e
// non all'entrata in vigore, che può avvenire più tardi o per mano di chi approva.
func (s *Service) requireChanges(ctx context.Context, tx pgx.Tx, actor core.Actor, typeKey string, c VersionChanges) error {
	if len(c.Fields) > 0 {
		if err := fields.RequireAdmin(actor); err != nil {
			return err
		}
	}
	if len(c.Locks) > 0 || len(c.Corrections) > 0 {
		if err := fields.RequireLocks(ctx, tx, actor, typeKey); err != nil {
			return err
		}
	}
	if len(c.Reviews) > 0 {
		if s.Hooks.ReviewSettings.Check == nil {
			return core.Invalid("reviews", "qui le valutazioni non ci sono")
		}
		if err := s.Hooks.ReviewSettings.Check(ctx, tx, actor, c.Reviews); err != nil {
			return err
		}
	}
	if len(c.Links) == 0 {
		return nil
	}
	// Un legame tocca due elementi: lo cambia chi configura tutti i processi, non chi ne ha uno solo.
	if ok, err := config.CanConfigure(ctx, tx, actor, config.AreaProcesses, "", ""); err != nil {
		return err
	} else if !ok && !actor.Has(config.PermProcessAdmin) && !actor.Has("tenant.admin") {
		return core.ErrForbidden
	}
	for _, l := range c.Links {
		if err := s.CheckLink(l); err != nil {
			return err
		}
	}
	return nil
}

// ApplyChanges mette in vigore modifiche che non toccano il percorso: dati, blocchi, legami e valutazioni. Non serve
// una versione nuova del processo, che sarebbe uguale alla precedente.
func (s *Service) ApplyChanges(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, c VersionChanges) error {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return err
	}
	id, typeID, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return err
	}
	if len(c.PhaseMap) > 0 {
		return core.Invalid("phase_map", "le fasi cambiano solo con una nuova versione del processo")
	}
	t, err := core.LoadTypeByID(ctx, tx, typeID)
	if err != nil {
		return err
	}
	if err := s.requireChanges(ctx, tx, actor, t.Key, c); err != nil {
		return err
	}
	return s.applyChanges(ctx, tx, actor, id, t, c)
}

// applyChanges esegue le modifiche già autorizzate. Le fasi citate altrove si aggiornano prima, così le
// regole nuove, scritte con i nomi di dopo, trovano tutto al suo posto.
func (s *Service) applyChanges(ctx context.Context, tx pgx.Tx, actor core.Actor, processID string, t *core.TypeInfo, c VersionChanges) error {
	allowed := actor
	allowed.Permissions = append(slices.Clone(actor.Permissions), "tenant.admin")
	fs := fields.New(s.coreService)
	for _, f := range c.Fields {
		if err := applyField(ctx, tx, fs, allowed, t.Key, f); err != nil {
			return err
		}
	}
	for _, key := range slices.Sorted(maps.Keys(c.Locks)) {
		if _, err := fs.SetTypeLock(ctx, tx, allowed, t.Key, key, c.Locks[key]); err != nil {
			return err
		}
	}
	for _, key := range slices.Sorted(maps.Keys(c.Corrections)) {
		if err := fs.SetCorrection(ctx, tx, allowed, t.Key, key, c.Corrections[key]); err != nil {
			return err
		}
	}
	for _, l := range c.Links {
		if err := s.checkLinkPhases(ctx, tx, l); err != nil {
			return err
		}
		if err := s.SaveLink(ctx, tx, actor, l); err != nil {
			return err
		}
	}
	if len(c.Reviews) == 0 {
		return nil
	}
	return s.Hooks.ReviewSettings.Apply(ctx, tx, allowed, c.Reviews)
}

func applyField(ctx context.Context, tx pgx.Tx, fs *fields.Service, actor core.Actor, typeKey string, f FieldChange) error {
	ref := f.Key
	switch {
	case f.Remove:
		_, err := fs.DissociateField(ctx, tx, actor, ref, typeKey)
		return err
	case f.New != nil:
		created, err := fs.CreateField(ctx, tx, actor, *f.New)
		if err != nil {
			return err
		}
		ref = created.ID
	case f.Name != nil:
		if _, err := fs.UpdateField(ctx, tx, actor, ref, fields.FieldInput{Name: f.Name}); err != nil {
			return err
		}
	}
	if f.Rules == nil && f.New == nil {
		return nil
	}
	rules := fields.AssocInput{}
	if f.Rules != nil {
		rules = *f.Rules
	}
	_, err := fs.AssociateField(ctx, tx, actor, ref, typeKey, rules)
	return err
}

// checkLinkPhases controlla che le fasi scelte per un legame siano nel percorso dei due elementi.
func (s *Service) checkLinkPhases(ctx context.Context, tx pgx.Tx, l core.LinkSetting) error {
	def, _ := s.LinkByKey(l.Key)
	for _, side := range []struct{ typeKey, phase string }{{def.From, l.FromPhase}, {def.To, l.ToPhase}} {
		if side.phase == "" {
			continue
		}
		t, err := core.LoadType(ctx, tx, side.typeKey)
		if err != nil {
			return err
		}
		if core.PathIndex(t.States, side.phase) < 0 {
			return core.InvalidParam("validation.element_link.phase", "links", "phase", side.phase,
				"la fase «%s» non è nel percorso di %s", side.phase, t.Name)
		}
	}
	return nil
}

// remapPhases aggiorna chi cita per nome le fasi rinominate o tolte: regole dei campi, blocchi,
// politiche e richieste di approvazione, avvisi, guide, legami e impostazioni dei moduli.
func (s *Service) remapPhases(ctx context.Context, tx pgx.Tx, processID string, t *core.TypeInfo, phases map[string]string) error {
	if len(phases) == 0 {
		return nil
	}
	q := processsql.New(tx)
	raw, err := json.Marshal(phases)
	if err != nil {
		return err
	}
	if err := q.RemapNotices(ctx, processsql.RemapNoticesParams{Phases: raw, ProcessID: processID}); err != nil {
		return err
	}
	if err := q.RemapGuides(ctx, processsql.RemapGuidesParams{Phases: raw, ProcessID: processID}); err != nil {
		return err
	}
	// Il resto vale per il tipo, non per il processo: se una variante ha ancora quella fase, resta com'è.
	used, err := q.PhaseUsedElsewhere(ctx, processsql.PhaseUsedElsewhereParams{TypeID: t.ID, ProcessID: processID})
	if err != nil {
		return err
	}
	shared := maps.Clone(phases)
	for _, name := range used {
		delete(shared, name)
	}
	if len(shared) == 0 {
		return nil
	}
	if raw, err = json.Marshal(shared); err != nil {
		return err
	}
	from, to := []string{}, []string{}
	for _, l := range s.Hooks.ElementLinks {
		if l.From == t.Key {
			from = append(from, l.Key)
		}
		if l.To == t.Key {
			to = append(to, l.Key)
		}
	}
	for _, run := range []func() error{
		func() error {
			return q.RemapTypeFields(ctx, processsql.RemapTypeFieldsParams{Phases: raw, TypeID: t.ID})
		},
		func() error { return remapVisibility(ctx, q, t.ID, shared) },
		func() error { return q.RemapDataLocks(ctx, processsql.RemapDataLocksParams{Phases: raw, TypeID: t.ID}) },
		func() error {
			return q.RemapPolicyStages(ctx, processsql.RemapPolicyStagesParams{Phases: raw, TypeID: t.ID})
		},
		func() error {
			return q.RemapPolicyOutcomes(ctx, processsql.RemapPolicyOutcomesParams{Phases: raw, TypeID: t.ID})
		},
		func() error {
			return q.RemapPendingApprovals(ctx, processsql.RemapPendingApprovalsParams{Phases: raw, TypeID: t.ID})
		},
		func() error { return q.RemapLinksFrom(ctx, processsql.RemapLinksFromParams{Phases: raw, Keys: from}) },
		func() error { return q.RemapLinksTo(ctx, processsql.RemapLinksToParams{Phases: raw, Keys: to}) },
	} {
		if err := run(); err != nil {
			return err
		}
	}
	for _, fn := range s.Hooks.PhasesRenamed {
		if err := fn(ctx, tx, t.Key, shared); err != nil {
			return err
		}
	}
	return nil
}

// remapVisibility aggiorna le condizioni «si vede quando» dei campi che citano una fase.
func remapVisibility(ctx context.Context, q *processsql.Queries, typeID string, phases map[string]string) error {
	rows, err := q.ConditionalFields(ctx, typeID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		when := core.RenamePhases(r.VisibleWhen, phases)
		if when == r.VisibleWhen {
			continue
		}
		if err := q.SetVisibleWhen(ctx, processsql.SetVisibleWhenParams{ID: r.ID, VisibleWhen: when}); err != nil {
			return err
		}
	}
	return nil
}

// citingProblems avvisa se le regole di altri processi citano una fase che cambia nome: quelle stanno
// in versioni già pubblicate e le aggiorna chi segue quel processo.
func (s *Service) citingProblems(ctx context.Context, tx pgx.Tx, processID string, phases map[string]string) ([]core.Problem, error) {
	if len(phases) == 0 {
		return nil, nil
	}
	names := slices.Sorted(maps.Keys(phases))
	events := make([]string, len(names))
	for i, n := range names {
		events[i] = "linked:enter:" + n
	}
	procs, err := processsql.New(tx).ProcessesCitingPhase(ctx, processsql.ProcessesCitingPhaseParams{ProcessID: processID, Events: events, Phases: names})
	if err != nil {
		return nil, err
	}
	out := make([]core.Problem, 0, len(procs))
	for _, p := range procs {
		out = append(out, core.Problem{Level: "warning", Path: "phases",
			Msg: "il processo «" + p + "» ha una regola che cita una fase che cambia nome: aggiornala"})
	}
	return out, nil
}
