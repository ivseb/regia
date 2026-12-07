package devsecops

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/i18n"
)

// Cosa fanno oggi le pipeline, anche senza una politica (/devsecops/aderenza): per ogni servizio
// i controlli che le pipeline riportano (nei check_runs degli ultimi 90 giorni, l'ultima volta
// di ciascuno, con l'esecuzione che l'ha riportato), le analisi delle vulnerabilità, le SBOM e
// l'ultimo rilascio. I nomi dei controlli si traducono nel catalogo della politica (quella
// salvata o, senza, quella di partenza) con gli stessi alias dell'aderenza; quelli che il
// catalogo non conosce restano con il nome che arriva. Draft è una politica precompilata da
// quello che si vede: ogni controllo che gira è «avviso», o «blocca» se una pipeline lo
// dichiara bloccante; quello che non gira è spento. Chi configura sceglie cosa è bloccante e
// salva dall'editor della politica.

// observedDays: i check_runs più vecchi non dicono cosa fanno oggi le pipeline.
const observedDays = 90

// maxObservedServices: oltre, l'elenco si tronca (e lo dice).
const maxObservedServices = 400

// maxSilentNames: quanti nomi dei servizi senza dati si riportano.
const maxSilentNames = 8

// ObservedCheck è un controllo che una pipeline riporta per un servizio.
type ObservedCheck struct {
	Name        string    `json:"name"`                   // come lo riporta la pipeline
	Control     string    `json:"control,omitempty"`      // chiave del controllo del catalogo
	ControlName string    `json:"control_name,omitempty"` // nome del controllo del catalogo
	Mode        string    `json:"mode"`                   // off | warn | block; vuoto = non dichiarata
	Outcome     string    `json:"outcome"`                // passed | failed | skipped | not_run
	Summary     string    `json:"summary,omitempty"`
	URL         string    `json:"url,omitempty"` // il link del controllo, se la pipeline lo manda
	At          time.Time `json:"at"`
	Ref         string    `json:"ref,omitempty"`     // branch o pull request dell'esecuzione
	RunID       string    `json:"run_id,omitempty"`  // l'esecuzione (workflow) che l'ha riportato
	RunURL      string    `json:"run_url,omitempty"` // il link all'esecuzione
	Runs        int       `json:"runs"`              // in quante esecuzioni recenti compare
	// Family: la famiglia del controllo (adherence_families.go); Group: il nome senza la variante.
	Family string `json:"family"`
	Group  string `json:"group"`
}

// ObservedRun è l'ultima esecuzione dei controlli di un servizio.
type ObservedRun struct {
	At      time.Time `json:"at"`
	Commit  string    `json:"commit"`
	Ref     string    `json:"ref,omitempty"`
	RunID   string    `json:"run_id,omitempty"`
	URL     string    `json:"url,omitempty"`
	Verdict string    `json:"verdict"`
}

// ObservedArtifact è l'ultima analisi delle vulnerabilità, SBOM o rilascio di un servizio.
type ObservedArtifact struct {
	At      time.Time `json:"at"`
	Version string    `json:"version"`
	// Detail: gli scanner dell'analisi, il formato della SBOM, l'ambiente del rilascio.
	Detail string `json:"detail"`
}

// ObservedService è quello che le pipeline mandano per un servizio.
type ObservedService struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Repository     *string           `json:"repository"`
	ApplicationKey *string           `json:"application_key"`
	Application    *string           `json:"application"`
	LastRun        *ObservedRun      `json:"last_run"`
	Runs           int               `json:"runs"` // esecuzioni dei controlli negli ultimi 90 giorni
	Checks         []ObservedCheck   `json:"checks"`
	Vuln           *ObservedArtifact `json:"vuln"`
	SBOM           *ObservedArtifact `json:"sbom"`
	Release        *ObservedArtifact `json:"release"`
	// Families: i controlli riassunti per famiglia, nell'ordine di ObservedPipelines.Families.
	Families []ObservedFamily `json:"families"`
}

// ObservedControl conta i servizi che eseguono un controllo. Known falso: il catalogo non lo
// conosce (la chiave è quella che userebbe la politica precompilata).
type ObservedControl struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Services int    `json:"services"`
	Block    int    `json:"block"` // di questi, quanti lo dichiarano bloccante
	Known    bool   `json:"known"`
	Family   string `json:"family"`
	// Group: il nome senza la variante («e2e (2/4)» → «e2e»), per raggruppare le varianti.
	Group string `json:"group"`
}

// ObservedPipelines è la vista «Cosa fanno oggi le pipeline».
type ObservedPipelines struct {
	Services []ObservedService `json:"services"`
	Controls []ObservedControl `json:"controls"`
	// Families: le famiglie in colonna, nell'ordine.
	Families []string `json:"families"`
	// Silent: servizi senza nessun dato dalla pipeline (né controlli, né analisi, né SBOM, né rilasci).
	Silent int `json:"silent"`
	// SilentNames: i loro nomi (i primi), per dire quali sono.
	SilentNames []string `json:"silent_names"`
	// Catalog: «policy» se i nomi si leggono con la politica salvata, «default» con quella di partenza.
	Catalog      string    `json:"catalog"`
	Draft        PolicyDef `json:"draft"`
	CanConfigure bool      `json:"can_configure"`
	Truncated    bool      `json:"truncated"`
}

var nonKeyRe = regexp.MustCompile(`[^a-z0-9]+`)

// controlKeyOf: la chiave di un controllo che il catalogo non conosce, dal nome che arriva.
func controlKeyOf(name string) string {
	k := strings.Trim(nonKeyRe.ReplaceAllString(strings.ToLower(name), "_"), "_")
	if k == "" || k[0] < 'a' || k[0] > 'z' {
		k = "c_" + k
	}
	if len(k) > 40 {
		k = strings.TrimRight(k[:40], "_")
	}
	return k
}

// observedPipelines compone la vista. def è la politica salvata (nil se non c'è).
func observedPipelines(ctx context.Context, tx pgx.Tx, actor engine.Actor, def *PolicyDef) (*ObservedPipelines, error) {
	return observedPipelinesOf(ctx, tx, actor, def, nil)
}

// observedPipelinesOf è observedPipelines ristretta ai servizi delle applicazioni indicate
// (appIDs nil: tutti).
func observedPipelinesOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, def *PolicyDef, appIDs []string) (*ObservedPipelines, error) {
	out := &ObservedPipelines{Services: []ObservedService{}, Controls: []ObservedControl{}, SilentNames: []string{}, Families: observedFamilies, Catalog: "policy", CanConfigure: CanConfigure(actor)}
	catalog := def
	if catalog == nil {
		d := DefaultPolicyIn(i18n.Lang(ctx))
		catalog, out.Catalog = &d, "default"
	}
	idx := catalog.controlIndex()
	names := map[string]string{}
	for _, c := range catalog.Controls {
		names[c.Key] = c.Name
	}

	// I servizi con almeno un dato dalla pipeline; quelli di un'applicazione che chi guarda non
	// vede restano fuori.
	rows, err := tx.Query(ctx, `select s.id::text, s.name, s.repository, ae.ref, ae.title,
			exists (select 1 from check_runs c where c.service_id = s.id) or exists (select 1 from vuln_reports r where r.service_id = s.id)
			or exists (select 1 from sboms b where b.service_id = s.id) or exists (select 1 from releases rl where rl.service_id = s.id)
		from services s
		left join (select e.id, e.ref, e.title from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
			where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))) ae on ae.id = s.application_element_id
		where s.archived_at is null and (s.application_element_id is null or ae.id is not null) and ($1::uuid[] is null or s.application_element_id = any($1::uuid[]))
		order by ae.title nulls last, s.name`, appIDs)
	if err != nil {
		return nil, err
	}
	at := map[string]int{}
	var ids []string
	var sv ObservedService
	var active bool
	if _, err := pgx.ForEachRow(rows, []any{&sv.ID, &sv.Name, &sv.Repository, &sv.ApplicationKey, &sv.Application, &active}, func() error {
		if !active {
			out.Silent++
			if len(out.SilentNames) < maxSilentNames {
				out.SilentNames = append(out.SilentNames, sv.Name)
			}
			return nil
		}
		if len(out.Services) == maxObservedServices {
			out.Truncated = true
			return nil
		}
		x := sv
		x.Checks = []ObservedCheck{}
		at[x.ID] = len(out.Services)
		ids = append(ids, x.ID)
		out.Services = append(out.Services, x)
		return nil
	}); err != nil {
		return nil, err
	}
	out.Draft = observedDraft(def, catalog, nil)
	if len(ids) == 0 {
		return out, nil
	}
	svc := func(id string) *ObservedService { return &out.Services[at[id]] }

	// Ultima esecuzione e numero di esecuzioni recenti.
	rows, err = tx.Query(ctx, `select distinct on (c.service_id) c.service_id::text, c.at, c.commit, coalesce(c.ref, ''), c.run_id, coalesce(c.url, ''), c.verdict,
			count(*) filter (where c.at > now() - $2::int * interval '1 day') over (partition by c.service_id)
		from check_runs c where c.service_id = any($1::uuid[])
		order by c.service_id, (c.pull_request is null) desc, c.at desc`, ids, observedDays)
	if err != nil {
		return nil, err
	}
	var id string
	var run ObservedRun
	var runs int
	if _, err := pgx.ForEachRow(rows, []any{&id, &run.At, &run.Commit, &run.Ref, &run.RunID, &run.URL, &run.Verdict, &runs}, func() error {
		r := run
		s := svc(id)
		s.LastRun, s.Runs = &r, runs
		return nil
	}); err != nil {
		return nil, err
	}

	// I controlli: per nome, l'ultima volta che una pipeline l'ha riportato (fra le 50
	// esecuzioni più recenti degli ultimi 90 giorni), con l'esecuzione.
	rows, err = tx.Query(ctx, `
		with recent as (
			select c.service_id, c.at, coalesce(c.ref, '') as ref, c.run_id, coalesce(c.url, '') as url, c.checks,
				row_number() over (partition by c.service_id order by c.at desc) as rn
			from check_runs c where c.service_id = any($1::uuid[]) and c.at > now() - $2::int * interval '1 day'
		), seen as (
			select r.service_id, r.at, r.ref, r.run_id, r.url, x, lower(btrim(x ->> 'name')) as k
			from recent r, jsonb_array_elements(r.checks) x
			where r.rn <= 50 and coalesce(btrim(x ->> 'name'), '') <> ''
		)
		select distinct on (service_id, k) service_id::text, btrim(x ->> 'name'), coalesce(x ->> 'mode', ''), coalesce(x ->> 'outcome', ''),
			coalesce(x ->> 'summary', ''), coalesce(x ->> 'url', ''), at, ref, run_id, url,
			count(*) over (partition by service_id, k)
		from seen
		order by service_id, k, at desc`, ids, observedDays)
	if err != nil {
		return nil, err
	}
	var c ObservedCheck
	if _, err := pgx.ForEachRow(rows, []any{&id, &c.Name, &c.Mode, &c.Outcome, &c.Summary, &c.URL, &c.At, &c.Ref, &c.RunID, &c.RunURL, &c.Runs}, func() error {
		x := c
		if templateName(x.Name) {
			return nil // la definizione del job con la matrice non risolta, non un'esecuzione
		}
		if k, ok := idx[strings.ToLower(x.Name)]; ok {
			x.Control, x.ControlName = k, names[k]
		}
		x.Family, x.Group = checkFamily(x.Name, x.Control), checkGroup(x.Name)
		s := svc(id)
		s.Checks = append(s.Checks, x)
		return nil
	}); err != nil {
		return nil, err
	}

	// Ultima analisi delle vulnerabilità (con gli scanner degli ultimi 90 giorni), SBOM e rilascio.
	rows, err = tx.Query(ctx, `select r.service_id::text, max(r.scanned_at), (array_agg(r.version order by r.scanned_at desc))[1],
			array_to_string(array_agg(distinct r.scanner) filter (where r.scanned_at > now() - $2::int * interval '1 day'), ', ')
		from vuln_reports r where r.service_id = any($1::uuid[]) group by 1`, ids, observedDays)
	if err != nil {
		return nil, err
	}
	var a ObservedArtifact
	var detail *string
	if _, err := pgx.ForEachRow(rows, []any{&id, &a.At, &a.Version, &detail}, func() error {
		x := a
		x.Detail = deref(detail)
		svc(id).Vuln = &x
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `select distinct on (b.service_id) b.service_id::text, b.received_at, b.version, b.format
		from sboms b where b.service_id = any($1::uuid[]) order by b.service_id, b.received_at desc`, ids)
	if err != nil {
		return nil, err
	}
	if _, err := pgx.ForEachRow(rows, []any{&id, &a.At, &a.Version, &a.Detail}, func() error {
		x := a
		svc(id).SBOM = &x
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `select distinct on (r.service_id) r.service_id::text, r.released_at, r.version, coalesce(en.name, '')
		from releases r left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
		where r.service_id = any($1::uuid[]) order by r.service_id, r.released_at desc`, ids)
	if err != nil {
		return nil, err
	}
	if _, err := pgx.ForEachRow(rows, []any{&id, &a.At, &a.Version, &a.Detail}, func() error {
		x := a
		svc(id).Release = &x
		return nil
	}); err != nil {
		return nil, err
	}

	for i := range out.Services {
		out.Services[i].Families = serviceFamilies(&out.Services[i])
	}

	// Per controllo: quanti servizi lo eseguono (un esito diverso da «non eseguito»).
	ctl := map[string]*ObservedControl{}
	var order []string
	for _, s := range out.Services {
		seen := map[string]bool{}
		block := map[string]bool{}
		for _, ch := range s.Checks {
			if ch.Outcome == "not_run" {
				continue
			}
			key, name, known := ch.Control, ch.ControlName, ch.Control != ""
			if !known {
				key, name = controlKeyOf(ch.Name), ch.Name
				if names[key] != "" {
					// La chiave è già di un controllo del catalogo con un altro nome: non si sovrappone.
					key = clip(key, 31) + "_pipeline"
				}
			}
			if ctl[key] == nil {
				ctl[key] = &ObservedControl{Key: key, Name: name, Known: known, Family: ch.Family, Group: ch.Group}
				if known {
					ctl[key].Group = name
				}
				order = append(order, key)
			}
			seen[key] = true
			if ch.Mode == "block" {
				block[key] = true
			}
		}
		for k := range seen {
			ctl[k].Services++
			if block[k] {
				ctl[k].Block++
			}
		}
	}
	// Prima i controlli del catalogo nel suo ordine, poi gli altri per numero di servizi.
	pos := map[string]int{}
	for i, c := range catalog.Controls {
		pos[c.Key] = i
	}
	slices.SortStableFunc(order, func(a, b string) int {
		ca, cb := ctl[a], ctl[b]
		if ca.Known != cb.Known {
			if ca.Known {
				return -1
			}
			return 1
		}
		if ca.Known {
			return pos[a] - pos[b]
		}
		if ca.Services != cb.Services {
			return cb.Services - ca.Services
		}
		return strings.Compare(a, b)
	})
	for _, k := range order {
		out.Controls = append(out.Controls, *ctl[k])
	}
	out.Draft = observedDraft(def, catalog, out.Controls)
	return out, nil
}

// observedDraft: la politica precompilata da quello che le pipeline fanno. Senza politica salvata
// parte dal catalogo di partenza e ogni classe ha la stessa modalità per controllo: quella che si
// vede (blocca se una pipeline lo dichiara bloccante, altrimenti avviso), spento se non gira.
// Con una politica salvata aggiunge i controlli che non conosce e accende quelli spenti che
// girano, senza abbassare niente.
func observedDraft(saved, catalog *PolicyDef, seen []ObservedControl) PolicyDef {
	d := clonePolicy(catalog)
	mode := map[string]string{}
	for _, c := range seen {
		if !c.Known {
			if len(d.Controls) >= 30 {
				continue
			}
			d.Controls = append(d.Controls, Control{Key: c.Key, Name: c.Name, Aliases: aliasOf(c)})
		}
		mode[c.Key] = "warn"
		if c.Block > 0 {
			mode[c.Key] = "block"
		}
	}
	set := func(cl *Class) {
		if cl.Modes == nil {
			cl.Modes = map[string]string{}
		}
		for _, c := range d.Controls {
			m, ok := mode[c.Key]
			switch {
			case saved == nil && ok:
				cl.Modes[c.Key] = m
			case saved == nil:
				cl.Modes[c.Key] = "off"
			case ok && orOff(cl.Modes[c.Key]) == "off":
				cl.Modes[c.Key] = m
			case cl.Modes[c.Key] == "":
				cl.Modes[c.Key] = "off"
			}
		}
	}
	for i := range d.Classes {
		set(&d.Classes[i])
	}
	set(&d.Fallback)
	return d
}

// aliasOf: il nome con cui arriva un controllo nuovo, se è diverso dalla sua chiave.
func aliasOf(c ObservedControl) []string {
	if n := strings.ToLower(strings.TrimSpace(c.Name)); n != c.Key && n != "" {
		return []string{clip(n, 80)}
	}
	return nil
}

// clonePolicy copia la definizione (le mappe e le liste non si condividono).
func clonePolicy(p *PolicyDef) PolicyDef {
	d := *p
	d.Controls = slices.Clone(p.Controls)
	for i := range d.Controls {
		d.Controls[i].Aliases = slices.Clone(d.Controls[i].Aliases)
	}
	cl := func(c Class) Class {
		c.Criticality, c.Data, c.Exposure = slices.Clone(c.Criticality), slices.Clone(c.Data), slices.Clone(c.Exposure)
		m := make(map[string]string, len(c.Modes))
		for k, v := range c.Modes {
			m[k] = v
		}
		c.Modes = m
		return c
	}
	d.Classes = make([]Class, len(p.Classes))
	for i, c := range p.Classes {
		d.Classes[i] = cl(c)
	}
	d.Fallback = cl(p.Fallback)
	return d
}
