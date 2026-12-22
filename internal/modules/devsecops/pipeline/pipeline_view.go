package pipeline

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/i18n"
)

// ---------------------------------------------------------------------------
// Pannello della pipeline di un'applicazione: «cosa manca»

// ChecklistItem è una voce dell'elenco guidato.
type ChecklistItem struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	State  string `json:"state"` // ok | todo | info
	Detail string `json:"detail,omitempty"`
	Action string `json:"action,omitempty"` // policy | repository | propose | github | template
}

// AppPipeline è la scheda «Pipeline» di un'applicazione.
type AppPipeline struct {
	Configured  bool            `json:"configured"`
	Version     int             `json:"version"`
	Application AppAdherence    `json:"application"`
	Items       []ChecklistItem `json:"items"`
	CanConfig   bool            `json:"can_configure"`
}

// PipelinePanel compone la scheda della pipeline per un'applicazione (chiave o id) o, per un
// asset logico, per le sue applicazioni.
type PipelineSubject struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

// PipelineView è la risposta: una o più applicazioni con l'elenco guidato per ciascuna.
type PipelineView struct {
	Subject      PipelineSubject `json:"subject"`
	Configured   bool            `json:"configured"`
	Version      int             `json:"version"`
	Applications []AppPipeline   `json:"applications"`
	CanConfigure bool            `json:"can_configure"`
}

// PipelineOf restituisce la pipeline guidata di un'applicazione o, per un asset logico, di tutte le
// sue applicazioni, con lo stato di aderenza alla politica. Richiede il permesso di lettura;
// per altri tipi di elemento risponde con errore di validazione.
func (s *Service) PipelineOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*PipelineView, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	id, key, title, typ, err := vulns.ElementRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	var appIDs []string
	switch typ {
	case architecture.AssetType:
		if appIDs, err = vulns.AssetApps(ctx, tx, id); err != nil {
			return nil, err
		}
	case architecture.AppType:
		appIDs = []string{id}
	default:
		return nil, engine.InvalidCode("validation.devsecops.pipeline_ref_scope", "ref", "la pipeline è di un asset logico o di un'applicazione")
	}
	v := &PipelineView{Subject: PipelineSubject{ID: id, Key: key, Title: title, Type: typ}, Applications: []AppPipeline{}, CanConfigure: core.CanConfigure(actor)}
	def, ver, err := LoadPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	def = def.in(i18n.Lang(ctx))
	v.Configured, v.Version = def != nil, ver
	exposure := ""
	if def != nil {
		exposure = def.ExposureField
	}
	if len(appIDs) == 0 {
		return v, nil
	}
	apps, _, err := loadFleet(ctx, tx, exposure, appIDs)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		ap := AppPipeline{Configured: def != nil, Version: ver, CanConfig: v.CanConfigure}
		if def != nil {
			ap.Application = evalApp(def, a)
		} else {
			ap.Application = AppAdherence{ID: a.ID, Key: a.Key, Name: a.Name, Code: a.Code, Services: []ServiceAdherence{}, Missing: []string{}, Required: []ControlState{}}
		}
		if ap.Items, err = s.checklist(ctx, tx, def, ver, a, ap.Application); err != nil {
			return nil, err
		}
		for i := range ap.Items {
			ap.Items[i].Label, ap.Items[i].Detail = i18n.Phrase(i18n.Lang(ctx), ap.Items[i].Label), i18n.Phrase(i18n.Lang(ctx), ap.Items[i].Detail)
		}
		v.Applications = append(v.Applications, ap)
	}
	return v, nil
}

func (s *Service) checklist(ctx context.Context, tx pgx.Tx, def *PolicyDef, ver int, a *fleetApp, ev AppAdherence) ([]ChecklistItem, error) {
	var items []ChecklistItem
	add := func(key, label, state, detail, action string) {
		items = append(items, ChecklistItem{Key: key, Label: label, State: state, Detail: detail, Action: action})
	}
	if def == nil {
		add("policy", "La politica della pipeline è definita", "todo", "Nessuna politica salvata: non si sa cosa richiedere a questa applicazione.", "policy")
	} else {
		add("policy", "La politica della pipeline è definita", "ok", fmt.Sprintf("Classe «%s», versione %d della politica.", ev.Class, ver), "")
	}
	if len(a.Services) == 0 {
		add("repository", "Un repository è associato all'applicazione", "todo", "Nessun servizio o repository collegato: la pipeline non può essere letta.", "repository")
	} else {
		add("repository", "Un repository è associato all'applicazione", "ok", plural(len(a.Services), "servizio collegato", "servizi collegati")+".", "")
	}
	runs := 0
	for _, sv := range a.Services {
		if sv.HasRun {
			runs++
		}
	}
	switch {
	case len(a.Services) == 0:
	case runs == 0:
		add("pipeline", "La pipeline invia gli esiti dei controlli", "todo", "Nessun esito ricevuto: il repository non ha ancora una pipeline che lo dichiari.", "propose")
	default:
		add("pipeline", "La pipeline invia gli esiti dei controlli", "ok", fmt.Sprintf("%d servizi su %d hanno inviato almeno un esito.", runs, len(a.Services)), "")
	}
	if def != nil && runs > 0 {
		if len(ev.Missing) == 0 {
			add("controls", "I controlli richiesti dalla politica girano", "ok", "Tutti i controlli richiesti sono presenti nella modalità giusta.", "")
		} else {
			var names []string
			for _, c := range ev.Required {
				if slices.Contains(ev.Missing, c.Key) {
					names = append(names, fmt.Sprintf("%s (%s)", c.Name, modeIt[c.Required]))
				}
			}
			add("controls", "I controlli richiesti dalla politica girano", "todo", "Mancano o sono troppo deboli: "+strings.Join(names, ", ")+".", "propose")
		}
	}
	if len(a.Services) > 0 {
		ids := make([]string, len(a.Services))
		for i, sv := range a.Services {
			ids[i] = sv.ID
		}
		counts, err := pipelinesql.New(tx).AdherenceReleaseSbomCounts(ctx, ids)
		if err != nil {
			return nil, err
		}
		rel, sbom := int(counts.Releases), int(counts.Sboms)
		add("releases", "I rilasci arrivano da una pipeline", map[bool]string{true: "ok", false: "info"}[rel > 0], map[bool]string{true: plural(rel, "rilascio registrato", "rilasci registrati") + ".", false: "Nessun rilascio registrato."}[rel > 0], "")
		add("sbom", "Le SBOM sono allegate ai rilasci", map[bool]string{true: "ok", false: "info"}[sbom > 0], map[bool]string{true: plural(sbom, "SBOM ricevuta", "SBOM ricevute") + ".", false: "Nessuna SBOM ricevuta."}[sbom > 0], "")
	}
	return items, nil
}
