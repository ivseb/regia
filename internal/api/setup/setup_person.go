package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/modules/setup"
	"regia/internal/modules/work"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/strictjson"
	"regia/internal/platform/tenant"
)

const personaKey = "solo_person"

// setupParams sono i parametri facoltativi di un modello (oggi solo di solo_person).
type setupParams struct {
	BoardKey string `json:"board_key"` // chiave dello spazio e della board (HL)
	TeamName string `json:"team_name"` // nome del team (Home lab)
}

const (
	personaDefaultKey  = "HL"
	personaDefaultTeam = "Home lab"
)

var personaBoardKeyRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,19}$`)

var (
	// Tipi che restano in uso e tipi di partenza che si archiviano se non hanno elementi.
	personaTypes   = []string{"task", "bug", "idea"}
	personaRetired = []string{"story", "epic", "sprint"}
	// Moduli accesi e spenti: Architettura serve al catalogo delle applicazioni del connettore.
	personaOn  = []string{"work", "projects", "devsecops", "knowledge", "architecture"}
	personaOff = []string{"demand", "grc"}
)

// personaFlow è il flusso dei tre tipi: come il pacchetto di partenza del task, senza «In revisione»
// e senza il gate sull'assegnatario.
const personaFlow = `{
  "phases": [
    {"name": "Da fare", "category": "todo", "color": "#6B7280"},
    {"name": "In corso", "category": "in_progress", "color": "#3550C8"},
    {"name": "Fatto", "category": "done", "color": "#1F2937"},
    {"name": "Annullato", "category": "cancelled", "color": "#6B7280", "off_path": true}
  ],
  "initial": "Da fare",
  "transitions": [
    {"from": ["Da fare"], "to": "In corso", "label": "Inizia"},
    {"from": ["In corso"], "to": "Fatto", "label": "Chiudi"},
    {"from": ["In corso"], "to": "Da fare", "label": "Rimetti da fare"},
    {"from": ["Fatto"], "to": "In corso", "label": "Riapri"},
    {"from": ["Da fare", "In corso"], "to": "Annullato", "label": "Annulla"},
    {"from": ["Annullato"], "to": "Da fare", "label": "Ripristina"}
  ]
}`

const personaNotes = "Persona sola / home lab: Da fare, In corso, Fatto"

var personaPhaseNames = []string{"Da fare", "In corso", "Fatto", "Annullato"}

// setupParamsOf legge i parametri: dalla query nell'anteprima (GET), dal corpo, se c'è, nell'applicazione.
func setupParamsOf(w http.ResponseWriter, r *http.Request) (setupParams, bool) {
	var par setupParams
	if r.Method == http.MethodGet {
		par.BoardKey, par.TeamName = r.URL.Query().Get("board_key"), r.URL.Query().Get("team_name")
		return par, true
	}
	if r.Body == nil || r.ContentLength == 0 {
		return par, true
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, shared.MaxJSONBody))
	if err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_json", "corpo della richiesta non leggibile")
		return par, false
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return par, true
	}
	if err := strictjson.Unmarshal(b, &par); err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_json", fmt.Sprintf("JSON non valido: %v", err))
		return par, false
	}
	return par, true
}

func personaState(was bool) string {
	if was {
		return "present"
	}
	return "new"
}

func personaAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor, typeKey string) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "type.update", EntityType: "element_type", ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, typeArchivePayload{Type: typeKey, Changed: []string{"archived"}, Model: personaKey})
}

// runPersona esegue il modello e restituisce l'elenco di ciò che nasce e di ciò che c'era già.
func (s *Server) runPersona(ctx context.Context, tx pgx.Tx, p *auth.Principal, actor engine.Actor, par setupParams, lang string) ([]setupItem, error) {
	before, err := takeSnap(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, prov := range []provisionFn{architecture.ProvisionBase, work.Provision, projects.Provision, knowledge.Provision} {
		if err := prov(ctx, tx, p.MemberID); err != nil {
			return nil, err
		}
	}
	adm := actor
	adm.Permissions = append(slices.Clone(actor.Permissions), engine.PermProcessAdmin, "tenant.admin")
	var items []setupItem

	items, err = personaModules(ctx, tx, p, before, items)
	if err != nil {
		return nil, err
	}
	items, err = s.personaTypes(ctx, tx, actor, adm, items)
	if err != nil {
		return nil, err
	}

	// Campi: solo la priorità.
	removed, err := setup.RemoveTypeFields(ctx, tx, personaTypes, []string{work.FieldPoints, work.FieldEstimate})
	if err != nil {
		return nil, err
	}
	prio, err := setup.FieldName(ctx, tx, work.FieldPriority)
	if err != nil {
		return nil, err
	}
	items = append(items, setupItem{Kind: "field", Key: work.FieldPriority, Name: prio, State: personaState(removed == 0)})

	// Flusso: nuova versione del processo di ciascun tipo, se non è già quello.
	for _, tk := range personaTypes {
		it, err := s.personaFlow(ctx, tx, adm, tk)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}

	items, err = personaRetireTypes(ctx, tx, actor, items)
	if err != nil {
		return nil, err
	}

	// Team e board.
	bi, err := s.personaBoard(ctx, tx, p, adm, par)
	if err != nil {
		return nil, err
	}
	items = append(items, bi...)

	if err := tenant.Localize(ctx, tx, lang); err != nil {
		return nil, err
	}
	sortSetupItems(items)
	return items, nil
}

// personaModules elenca i moduli del modello e li accende o spegne.
func personaModules(ctx context.Context, tx pgx.Tx, p *auth.Principal, before *setupSnap, items []setupItem) ([]setupItem, error) {
	for _, mod := range personaOn {
		if def, ok := shared.ModuleByKey(mod); ok {
			items = append(items, setupItem{Kind: "module", Key: mod, Name: def.Name, State: personaState(!before.modules[mod])})
		}
	}
	for _, mod := range personaOff {
		if def, ok := shared.ModuleByKey(mod); ok {
			items = append(items, setupItem{Kind: "module", Key: mod, Name: def.Name, State: personaState(before.modules[mod]), Off: true})
		}
	}
	for mod, on := range map[string]bool{"work": true, "devsecops": true, "knowledge": true, "architecture": true, "demand": false, "grc": false} {
		if err := setup.SetModuleEnabled(ctx, tx, mod, p.MemberID, on); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// personaTypes sistema i tipi «Attività», «Bug» e «Idea» del modello.
func (s *Server) personaTypes(ctx context.Context, tx pgx.Tx, actor, adm engine.Actor, items []setupItem) ([]setupItem, error) {
	// Tipi: Task diventa «Attività» (l'inglese resta «Task»).
	renamed, err := setup.RenameTaskType(ctx, tx)
	if err != nil {
		return nil, err
	}
	items = append(items, setupItem{Kind: "type", Key: "task", Name: "Attività", State: personaState(renamed == 0)})
	bugName, err := setup.BugTypeName(ctx, tx)
	if err != nil {
		return nil, err
	}
	items = append(items, setupItem{Kind: "type", Key: "bug", Name: bugName, State: "present"})

	// Idea: tipo nuovo del modulo work copiato dall'Attività (fasi, campi e spazi); se esiste archiviato si ripristina.
	ideaNew := false
	ideaArchived, err := setup.IdeaTypeArchivedAt(ctx, tx)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if _, err := s.Engine.CreateType(ctx, tx, adm, engine.TypeCreate{Key: "idea", Name: "Idea", PluralName: "Idee", Module: "work", From: "task"}); err != nil {
			return nil, err
		}
		ideaNew = true
	case err != nil:
		return nil, err
	case ideaArchived != nil:
		if err := setup.RestoreIdeaType(ctx, tx); err != nil {
			return nil, err
		}
		if err := personaAudit(ctx, tx, actor, "idea"); err != nil {
			return nil, err
		}
		ideaNew = true
	}
	if err := setup.LabelIdeaEnglish(ctx, tx); err != nil {
		return nil, err
	}
	items = append(items, setupItem{Kind: "type", Key: "idea", Name: "Idea", State: personaState(!ideaNew)})
	return items, nil
}

// personaRetireTypes archivia i tipi di partenza che non servono, ma solo se non hanno elementi.
func personaRetireTypes(ctx context.Context, tx pgx.Tx, actor engine.Actor, items []setupItem) ([]setupItem, error) {
	list, err := setup.RetiredTypes(ctx, tx, personaRetired)
	if err != nil {
		return nil, err
	}
	for _, x := range list {
		switch {
		case x.Archived:
			items = append(items, setupItem{Kind: "type", Key: x.Key, Name: x.Name, State: "present", Off: true})
		case x.Empty:
			if err := setup.ArchiveType(ctx, tx, x.Key); err != nil {
				return nil, err
			}
			if err := personaAudit(ctx, tx, actor, x.Key); err != nil {
				return nil, err
			}
			items = append(items, setupItem{Kind: "type", Key: x.Key, Name: x.Name, State: "new", Off: true})
		}
	}
	return items, nil
}

// sortSetupItems ordina l'elenco per genere, poi accesi prima di spenti, poi per nome.
func sortSetupItems(items []setupItem) {
	order := map[string]int{"module": 0, "type": 1, "field": 2, "process": 3, "team": 4, "board": 5}
	slices.SortStableFunc(items, func(a, b setupItem) int {
		if a.Kind != b.Kind {
			return order[a.Kind] - order[b.Kind]
		}
		if a.Off != b.Off {
			if a.Off {
				return 1
			}
			return -1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}

// personaFlow pubblica sul processo del tipo la versione col flusso del modello, se la corrente è diversa.
func (s *Server) personaFlow(ctx context.Context, tx pgx.Tx, adm engine.Actor, typeKey string) (setupItem, error) {
	ref, err := setup.FirstProcessKey(ctx, tx, typeKey)
	if err != nil {
		return setupItem{}, fmt.Errorf("processo del tipo %s: %w", typeKey, err)
	}
	info, err := s.Engine.GetProcess(ctx, tx, adm, ref)
	if err != nil {
		return setupItem{}, err
	}
	it := setupItem{Kind: "process", Key: ref, Name: info.Name, State: "present"}
	cur := info.Current
	same := cur != nil && len(cur.Gates) == 0 && len(cur.Phases) == len(personaPhaseNames)
	if same {
		for i, ph := range cur.Phases {
			if ph.Name != personaPhaseNames[i] {
				same = false
			}
		}
	}
	if !same {
		if _, err := s.Engine.SaveDraft(ctx, tx, adm, ref, []byte(personaFlow), personaNotes); err != nil {
			return setupItem{}, err
		}
		if _, problems, err := s.Engine.Publish(ctx, tx, adm, ref, personaNotes); err != nil {
			return setupItem{}, fmt.Errorf("flusso del tipo %s: %w %v", typeKey, err, problems)
		}
		it.State = "new"
	}
	// Le fasi che il flusso non usa più (In revisione, Da verificare) non devono comparire tra le colonne
	// della board: si archiviano le opzioni senza elementi.
	err = setup.ArchiveUnusedPhases(ctx, tx, typeKey, personaPhaseNames)
	return it, err
}

// CheckBoardKey controlla la chiave scelta per la board di un team (modello «Persona sola» e
// creazione del team): forma valida e non già usata da un altro spazio.
func CheckBoardKey(ctx context.Context, tx pgx.Tx, key string) error {
	if !personaBoardKeyRe.MatchString(key) {
		return engine.InvalidValue("board_key", "chiave non valida: lettere maiuscole e cifre, inizia con una lettera, al massimo 20 caratteri")
	}
	used, err := setup.SpaceKeyUsed(ctx, tx, key)
	if err != nil {
		return err
	}
	if used {
		return engine.Duplicate("board_key", "la chiave %s è già usata da un altro spazio", key)
	}
	return nil
}

// personaBoard crea il team (il referente è chi applica il modello), lo spazio di delivery e la board
// kanban senza sprint, con i tipi task, bug e idea e le sole colonne che hanno fasi.
func (s *Server) personaBoard(ctx context.Context, tx pgx.Tx, p *auth.Principal, adm engine.Actor, par setupParams) ([]setupItem, error) {
	name := strings.TrimSpace(par.TeamName)
	if name == "" {
		name = personaDefaultTeam
	}
	found, err := setup.FindTeamByName(ctx, tx, name)
	teamID, spaceID, spaceKey := found.ID, found.SpaceID, found.SpaceKey
	hasTeam := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	teamItem := setupItem{Kind: "team", Key: "team", Name: name, State: "present"}
	if hasTeam && spaceID != nil {
		return []setupItem{teamItem, {Kind: "board", Key: *spaceKey, Name: *spaceKey + " · Kanban", State: "present"}}, nil
	}
	key := strings.ToUpper(strings.TrimSpace(par.BoardKey))
	if key == "" {
		key = personaDefaultKey
	}
	if err := CheckBoardKey(ctx, tx, key); err != nil {
		return nil, err
	}
	if !hasTeam {
		if teamID, err = s.Architecture.CreateTeam(ctx, tx, adm, architecture.TeamInput{Name: name, LeadID: p.MemberID}); err != nil {
			return nil, err
		}
		teamItem.State = "new"
	}
	if err := setup.AddTeamMember(ctx, tx, teamID, p.MemberID); err != nil {
		return nil, err
	}
	id, err := work.EnsureTeamSpace(ctx, tx, adm, work.SpaceInput{TeamID: teamID, Key: key, Name: name})
	if err != nil {
		return nil, err
	}
	if err := setup.AddSpaceTypes(ctx, tx, id, personaTypes); err != nil {
		return nil, err
	}
	// Il modello kanban calcola le colonne dalle fasi dei tipi della board; quelle senza fasi si tolgono.
	base, err := s.Work.Settings(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	base.Types = slices.Clone(personaTypes)
	st, err := work.ModelSettings(ctx, tx, "kanban", *base)
	if err != nil {
		return nil, err
	}
	st.Columns = slices.DeleteFunc(st.Columns, func(c work.BoardColumn) bool { return len(c.Phases) == 0 })
	raw, _ := json.Marshal(st)
	if err := setup.UpsertBoardView(ctx, tx, db.NewID(), "Board "+key, raw, id, "board:"+id); err != nil {
		return nil, err
	}
	return []setupItem{teamItem, {Kind: "board", Key: key, Name: key + " · Kanban", State: "new"}}, nil
}
