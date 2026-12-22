//go:build devtools

package bench

// Dati dei moduli per il benchmark esteso (2026-11-24): impatti, valutazioni, requisiti con le
// celle della matrice, epic, story e task negli sprint dei team, commenti, attività,
// notifiche e campi personalizzati. Le proporzioni sul totale degli elementi del tenant:
//
//	business request 40% · impatti ~15% · valutazioni ~4% · requisiti ~12% · epic ~2% ·
//	story ~13% · task ~13% (più 300 requisiti × 30 impatti su una richiesta grande)
//
// I dati di riferimento (team, spazi di delivery, applicazioni, sprint, campo personalizzato)
// passano dai servizi dei moduli; il volume va con COPY, come le richieste.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/work"
	"regia/internal/platform/db"
)

var (
	categories = []string{"Sicurezza", "Crittografia", "Continuità", "Privacy", "Documentazione", "Accessibilità", "Prestazioni"}
	reqTitles  = []string{"Cifratura dei dati in transito", "Accesso con autenticazione a più fattori", "Registro degli accessi amministrativi",
		"Backup giornaliero con prova di ripristino", "Segreti fuori dal codice sorgente", "Nessuna vulnerabilità critica aperta",
		"Conservazione dei log per 12 mesi", "Manuale operativo aggiornato", "Pagine conformi alle linee guida di accessibilità",
		"Tempi di risposta sotto i 2 secondi"}
	storyVerbs = []string{"Pagina", "Servizio", "Integrazione", "Report", "Notifica", "Ricerca", "Esportazione", "Validazione", "Migrazione", "Configurazione"}
	storyObjs  = []string{"dei contratti", "delle fatture", "dei clienti", "dei fornitori", "degli ordini", "dei ticket", "delle utenze", "dei pagamenti", "dei documenti", "delle scadenze"}
	commentTxt = []string{"Ho aggiornato la stima dopo il confronto con il team.", "Serve il parere della sicurezza prima di procedere.",
		"Il fornitore ha confermato le date.", "Allego il verbale della riunione di avvio.", "Ok per me, procediamo con la pianificazione.",
		"Ci sono dipendenze con il progetto dei pagamenti.", "Il cliente interno chiede di anticipare il rilascio.", "Da rivedere dopo il collaudo."}
)

// moduleSeeder tiene lo stato della generazione dei dati dei moduli: generatore, numeratori e quote sul totale.
type moduleSeeder struct {
	ctx  context.Context
	d    *db.DB
	x    *ids
	r    *refs
	rnd  *rand.Rand
	g    *gen
	now  time.Time
	reqs []request
	// next è il prossimo numero libero nello spazio delle richieste; spaceNum e spaceRank sono i numeratori e
	// le posizioni di ogni spazio dei team.
	next      int64
	spaceNum  []int64
	spaceRank []int
	counts    map[string]int
	// Quote sul totale (vedi il commento in testa al file).
	workDone, workTarget     int
	workProb                 float64
	impactShare, reviewShare float64
}

// demNum assegna il prossimo numero dello spazio delle richieste.
func (m *moduleSeeder) demNum() int64 { m.next++; return m.next - 1 }

// st dà lo stato di un tipo per nome; un nome inesistente è un errore di programmazione.
func (m *moduleSeeder) st(typ, name string) state {
	s, ok := m.r.states[typ][name]
	if !ok {
		panic(fmt.Sprintf("fase %q del tipo %s inesistente", name, typ))
	}
	return s
}

// seedModules genera i dati dei moduli per le richieste già caricate. total è il numero di
// elementi del tenant da raggiungere (richieste comprese).
func seedModules(ctx context.Context, d *db.DB, x *ids, r *refs, rnd *rand.Rand, total int, log *slog.Logger) error {
	reqs, err := loadRequests(ctx, d, x)
	if err != nil {
		return err
	}
	m := &moduleSeeder{ctx: ctx, d: d, x: x, r: r, rnd: rnd, reqs: reqs, g: newGen(), counts: map[string]int{}}
	if err := d.Owner.QueryRow(ctx, "select coalesce(max(number), 0) + 1 from elements where tenant_id = $1 and space_id = $2", x.tenant, x.space).Scan(&m.next); err != nil {
		return err
	}
	m.spaceNum = make([]int64, len(r.spaces))
	m.spaceRank = make([]int, len(r.spaces))
	for i, sp := range r.spaces {
		// Gli sprint creati dal servizio occupano già i primi numeri dello spazio.
		if err := d.Owner.QueryRow(ctx, "select coalesce(max(number), 0) + 1 from elements where tenant_id = $1 and space_id = $2", x.tenant, sp).Scan(&m.spaceNum[i]); err != nil {
			return err
		}
	}
	m.now = time.Now().UTC()
	m.setShares(total)
	for i, req := range reqs {
		if err := m.seedRequest(req); err != nil {
			return err
		}
		if (i+1)%100_000 == 0 {
			log.Info("moduli", "richieste", i+1, "di", len(reqs), "conteggi", m.counts)
		}
	}
	m.seedBigRequest()
	m.seedAdminNotifications()
	if err := m.g.flush(ctx, d); err != nil {
		return err
	}
	if err := m.finalizeSpaces(); err != nil {
		return err
	}
	log.Info("moduli caricati", "conteggi", m.counts)
	return nil
}

// setShares calcola le quote di impatti, valutazioni e lavoro sul totale degli elementi da raggiungere.
func (m *moduleSeeder) setShares(total int) {
	eligible, accepted := 0, 0
	for _, q := range m.reqs {
		switch q.state {
		case "Pianificazione", "In esecuzione", "Chiusa":
			accepted++
			eligible++
		case "Valutazione", "Prioritizzazione", "Approvazione":
			eligible++
		}
	}
	eligible, accepted = max(eligible, 1), max(accepted, 1)
	m.impactShare = float64(total) * 0.15 / 1.5 / float64(eligible) // richieste con impatti (1-2 a testa)
	m.reviewShare = float64(total) * 0.04 / float64(eligible)
	m.workTarget = int(float64(total) * 0.28)
	// Ogni impatto accettato con il suo epic porta in media 6 story e 9 task.
	m.workProb = float64(m.workTarget) / (float64(accepted) * min(m.impactShare, 1) * 1.5 * 15)
}

// addRequirement genera un requisito con la sua cella della matrice, nello stato coerente con quello dell'impatto.
func (m *moduleSeeder) addRequirement(req request, impact, impactState string, scope string, title string, created time.Time) {
	x, r, rnd, g, now, counts := m.x, m.r, m.rnd, m.g, m.now, m.counts
	id := db.NewID()
	var name, stage, progress string
	switch impactState {
	case "Accettato":
		name, stage, progress = "Accettato", "accepted", "open"
	case "In realizzazione":
		if rnd.IntN(3) == 0 {
			name, stage, progress = "Da verificare", "to_verify", "to_verify"
		} else {
			name, stage, progress = "In realizzazione", "implementing", "open"
		}
	case "Rilasciato":
		name, stage, progress = "Verificato", "verified", "verified"
	default:
		name, stage, progress = "Proposto", "proposed", "open"
	}
	parent := req.id
	var impactID any
	if scope == "application" {
		parent, impactID = impact, impact
	}
	upd := between(rnd, created, now)
	g.elem(x, id, x.space, r.types["requirement"], m.demNum(), title, "Requisito di esempio del benchmark.", m.st("requirement", name),
		nil, pick(rnd, x.members), parent, nil, nil, nil, "{}", created, upd)
	g.add("ext_requirement", reqCols, x.tenant, id, req.id, impactID, scope, "manual", pick(rnd, categories), "Verifica manuale", pick(rnd, r.revTeams), stage, created)
	var implBy, implAt, verBy, verAt any
	if progress != "open" {
		implBy, implAt = pick(rnd, x.members), upd
	}
	if progress == "verified" {
		verBy, verAt = pick(rnd, x.members), upd
	}
	g.add("applicability", cellCols, x.tenant, db.NewID(), id, impact, req.id, "applicable", progress, implBy, implAt, verBy, verAt, created, upd)
	counts["requisiti"]++
}

// addWork genera un epic nello spazio del team, 4-8 story, 1-2 task per story, negli sprint per data.
func (m *moduleSeeder) addWork(impactID, impactState string, a app, created time.Time) {
	x, r, rnd, g, now, counts := m.x, m.r, m.rnd, m.g, m.now, m.counts
	si := 0
	for i, t := range r.teams {
		if t == a.team {
			si = i
		}
	}
	space := r.spaces[si]
	epicState := map[string]string{"Accettato": "Da fare", "In realizzazione": "In corso", "Rilasciato": "Fatto"}[impactState]
	epic := db.NewID()
	m.spaceRank[si]++
	g.elem(x, epic, space, r.types["epic"], m.spaceNum[si], "Epic · "+a.name, "", m.st("epic", epicState), pick(rnd, x.members), pick(rnd, x.members),
		impactID, fmt.Sprintf("h%09d1", m.spaceRank[si]), nil, nil, fmt.Sprintf(`{"priorita":%q}`, pick(rnd, r.priorities)), created, between(rnd, created, now))
	m.spaceNum[si]++
	counts["epic"]++
	for s, ns := 0, 4+rnd.IntN(5); s < ns; s++ {
		sc := between(rnd, created, now)
		// Lo sprint è quello della data di creazione (o uno futuro per le story ancora da fare).
		var sp *sprint
		for k := range r.sprints[si] {
			if !sc.Before(r.sprints[si][k].start) && sc.Before(r.sprints[si][k].end.Add(24*time.Hour)) {
				sp = &r.sprints[si][k]
			}
		}
		name := "Fatto"
		switch {
		case epicState == "Da fare":
			name = "Da fare"
		case epicState == "In corso" && sp != nil && sp.end.After(now):
			name = pick(rnd, []string{"Da fare", "In corso", "In corso", "In revisione", "Fatto"})
		case epicState == "In corso":
			name = pick(rnd, []string{"Fatto", "Fatto", "Fatto", "In corso"})
		}
		if rnd.IntN(25) == 0 {
			name = "Annullato"
		}
		prio := pick(rnd, r.priorities)
		pts := []int{1, 2, 3, 5, 8, 13}[rnd.IntN(6)]
		story := db.NewID()
		var asg any
		if name != "Da fare" || rnd.IntN(2) == 0 {
			asg = pick(rnd, x.members[:60])
		}
		m.spaceRank[si]++
		upd := between(rnd, sc, now)
		g.elem(x, story, space, r.types["story"], m.spaceNum[si], pick(rnd, storyVerbs)+" "+pick(rnd, storyObjs), "Come utente voglio poter lavorare senza passaggi manuali.",
			m.st("story", name), asg, pick(rnd, x.members), epic, fmt.Sprintf("h%09d1", m.spaceRank[si]), nil, nil,
			fmt.Sprintf(`{"priorita":%q,"punti":%d}`, prio, pts), sc, upd)
		m.spaceNum[si]++
		g.add("element_values", valCols, x.tenant, story, r.fields[work.FieldPriority], 0, nil, prio)
		g.add("element_values", valCols, x.tenant, story, r.fields[work.FieldPoints], 0, pts, nil)
		if sp != nil {
			g.add("relations", relCols, x.tenant, db.NewID(), r.plannedIn, story, sp.id, x.admin, sc)
		}
		counts["story"]++
		m.workDone++
		for t, nt := 0, 1+rnd.IntN(2); t < nt; t++ {
			tn := name
			if name == "In corso" || name == "In revisione" {
				tn = pick(rnd, []string{"Da fare", "In corso", "Fatto"})
			}
			task := db.NewID()
			m.spaceRank[si]++
			g.elem(x, task, space, r.types["task"], m.spaceNum[si], "Task: "+pick(rnd, storyVerbs)+" "+pick(rnd, storyObjs), "", m.st("task", tn), asg, pick(rnd, x.members), story,
				fmt.Sprintf("h%09d1", m.spaceRank[si]), nil, nil, fmt.Sprintf(`{"priorita":%q}`, prio), sc, between(rnd, sc, now))
			m.spaceNum[si]++
			g.add("element_values", valCols, x.tenant, task, r.fields[work.FieldPriority], 0, nil, prio)
			if sp != nil {
				g.add("relations", relCols, x.tenant, db.NewID(), r.plannedIn, task, sp.id, x.admin, sc)
			}
			counts["task"]++
			m.workDone++
		}
	}
}

// impactState dà lo stato dell'impatto che corrisponde alla fase della richiesta; vuoto se la fase non ne ha.
func (m *moduleSeeder) impactState(reqState string) string {
	rnd := m.rnd
	switch reqState {
	case "Valutazione":
		return pick(rnd, []string{"Da analizzare", "In analisi", "Stimato"})
	case "Prioritizzazione", "Approvazione":
		return "Stimato"
	case "Pianificazione":
		return "Accettato"
	case "In esecuzione":
		return "In realizzazione"
	case "Chiusa":
		return "Rilasciato"
	}
	return ""
}

// addImpact genera un impatto della richiesta sull'applicazione e ne restituisce l'id.
func (m *moduleSeeder) addImpact(req request, a app, ist string, created time.Time) string {
	x, r, rnd, g, now, counts := m.x, m.r, m.rnd, m.g, m.now, m.counts
	id := db.NewID()
	var start, due, effort any
	if ist != "Da analizzare" {
		effort = 5 + rnd.IntN(60)
	}
	if ist == "Accettato" || ist == "In realizzazione" || ist == "Rilasciato" {
		s := between(rnd, created, created.AddDate(0, 3, 0))
		start, due = s, s.AddDate(0, 0, 14+rnd.IntN(90))
	}
	g.elem(x, id, x.space, r.types["impact"], m.demNum(), a.name+" · "+req.title, "", m.st("impact", ist), nil, pick(rnd, x.members), req.id, nil, start, due, "{}", created, between(rnd, created, now))
	g.add("ext_impact", impCols, x.tenant, id, req.id, a.id, a.team, "change", effort)
	counts["impatti"]++
	return id
}

// seedImpacts genera gli impatti della richiesta (1-2 applicazioni) con i loro requisiti e il lavoro collegato.
func (m *moduleSeeder) seedImpacts(req request, ist string) {
	r, rnd := m.r, m.rnd
	if ist != "" && rnd.Float64() < m.impactShare {
		used := map[int]bool{}
		for k, nk := 0, 1+rnd.IntN(2); k < nk; k++ {
			ai := rnd.IntN(len(r.apps))
			if used[ai] {
				continue
			}
			used[ai] = true
			a := r.apps[ai]
			created := between(rnd, req.created, req.created.Add(30*24*time.Hour))
			imp := m.addImpact(req, a, ist, created)
			if rnd.IntN(5) < 4 {
				m.addRequirement(req, imp, ist, "application", pick(rnd, reqTitles), created)
			}
			if (ist == "Accettato" || ist == "In realizzazione" || ist == "Rilasciato") && m.workDone < m.workTarget && rnd.Float64() < m.workProb {
				m.addWork(imp, ist, a, created)
			}
		}
	}
}

// seedReview genera, con una certa probabilità, una valutazione della richiesta.
func (m *moduleSeeder) seedReview(req request, ist string) {
	x, r, rnd, g, now, counts := m.x, m.r, m.rnd, m.g, m.now, m.counts
	if ist != "" && rnd.Float64() < m.reviewShare {
		rt := pick(rnd, r.reviewType)
		id := db.NewID()
		name, stage := "Conclusa", "concluded"
		if req.state == "Valutazione" {
			name = pick(rnd, []string{"In compilazione", "Inviata al team", "In esame"})
			stage = map[string]string{"In compilazione": "compile", "Inviata al team": "submitted", "In esame": "exam"}[name]
		}
		created := between(rnd, req.created, req.created.Add(20*24*time.Hour))
		upd := between(rnd, created, now)
		g.elem(x, id, x.space, r.types["review"], m.demNum(), rt.name+" · "+req.title, "", m.st("review", name), nil, pick(rnd, x.members), req.id, nil, nil, nil, "{}", created, upd)
		var submitted, due, outcome, label, pol, decAt, decBy any
		if stage != "compile" {
			submitted, due = created, created.AddDate(0, 0, 7)
		}
		if stage == "concluded" {
			outcome, label, pol, decAt, decBy = rt.outcome, rt.label, rt.polarity, upd, pick(rnd, x.members)
		}
		g.add("ext_review", revCols, x.tenant, id, rt.id, rt.team, rt.template, req.id, false, stage, "{}", 4, 0, submitted, due, outcome, label, pol, decAt, decBy)
		counts["valutazioni"]++
	}
}

// seedComments genera commenti e attività sulla richiesta.
func (m *moduleSeeder) seedComments(req request) {
	x, rnd, g, now, counts := m.x, m.rnd, m.g, m.now, m.counts
	for c, nc := 0, rnd.IntN(3); c < nc; c++ {
		at := between(rnd, req.created, now)
		g.add("comments", comCols, x.tenant, db.NewID(), req.id, pick(rnd, x.members), `{"format":"markdown","mentions":[]}`, pick(rnd, commentTxt), at, at)
		g.add("activities", actCols, x.tenant, req.id, pick(rnd, x.members), "comment", nil, `{}`, at)
		counts["commenti"]++
	}
}

// seedNotification genera, con una certa probabilità, una notifica sulla richiesta: va soprattutto all'amministratore
// e alle prime persone, come per chi segue molte richieste.
func (m *moduleSeeder) seedNotification(req request) {
	x, rnd, g, now, counts := m.x, m.rnd, m.g, m.now, m.counts
	if rnd.IntN(3) == 0 {
		who := x.admin
		if rnd.IntN(4) > 0 {
			who = x.members[rnd.IntN(30)]
		}
		at := between(rnd, req.created, now)
		var read any
		if rnd.IntN(5) > 0 {
			read = at.Add(time.Hour)
		}
		payload, _ := json.Marshal(map[string]string{"from": "Triage", "to": req.state})
		g.add("notifications", notifCols, x.tenant, db.NewID(), who, req.id, "phase", string(payload), read, at)
		counts["notifiche"]++
	}
}

// seedRequest genera i dati dei moduli per una richiesta e scrive il lotto quando è abbastanza grande.
func (m *moduleSeeder) seedRequest(req request) error {
	ist := m.impactState(req.state)
	m.seedImpacts(req, ist)
	m.seedReview(req, ist)
	m.seedComments(req)
	m.seedNotification(req)
	if m.g.rows() < 60_000 {
		return nil
	}
	return m.g.flush(m.ctx, m.d)
}

// seedBigRequest genera la richiesta grande: 30 impatti e 300 requisiti di progetto, 9.000 celle della matrice.
func (m *moduleSeeder) seedBigRequest() {
	x, r, rnd, g, now, counts := m.x, m.r, m.rnd, m.g, m.now, m.counts
	big := request{id: db.NewID(), title: BigRequestTitle, state: "In esecuzione", created: now.AddDate(0, -8, 0)}
	g.elem(x, big.id, x.space, x.typ, m.demNum(), big.title, "Richiesta con molti impatti e requisiti, per misurare la matrice.", state{x.states["In esecuzione"], "in_progress"},
		nil, x.admin, nil, nil, nil, nil, fmt.Sprintf(`{"urgenza":%q}`, x.urgency[0]), big.created, now.Add(-time.Hour))
	g.add("ext_demand", []string{"tenant_id", "element_id", "requesting_unit_id", "driver", "is_mandatory", "estimate_low_cents", "estimate_high_cents", "currency"},
		x.tenant, big.id, x.units[0], "strategic", false, int64(200_000_000), int64(300_000_000), "EUR")
	g.add("role_assignments", []string{"tenant_id", "element_id", "role_id", "member_id", "group_id"}, x.tenant, big.id, x.roles["requester"], x.admin, nil)
	var bigImpacts []string
	for k := 0; k < 30; k++ {
		bigImpacts = append(bigImpacts, m.addImpact(big, r.apps[k], "In realizzazione", big.created))
	}
	for q := 0; q < 300; q++ {
		id := db.NewID()
		g.elem(x, id, x.space, r.types["requirement"], m.demNum(), fmt.Sprintf("%s (%03d)", pick(rnd, reqTitles), q+1), "", m.st("requirement", "In realizzazione"),
			nil, x.admin, big.id, nil, nil, nil, "{}", big.created, now.Add(-time.Hour))
		g.add("ext_requirement", reqCols, x.tenant, id, big.id, nil, "project", "manual", pick(rnd, categories), "Verifica manuale", pick(rnd, r.revTeams), "implementing", big.created)
		for _, imp := range bigImpacts {
			progress := pick(rnd, []string{"open", "open", "to_verify", "verified"})
			var implBy, implAt, verBy, verAt any
			if progress != "open" {
				implBy, implAt = pick(rnd, x.members), now.Add(-48*time.Hour)
			}
			if progress == "verified" {
				verBy, verAt = pick(rnd, x.members), now.Add(-24*time.Hour)
			}
			g.add("applicability", cellCols, x.tenant, db.NewID(), id, imp, big.id, "applicable", progress, implBy, implAt, verBy, verAt, big.created, now)
		}
		counts["requisiti"]++
	}
}

// seedAdminNotifications genera le notifiche dell'amministratore (inbox personali piene).
func (m *moduleSeeder) seedAdminNotifications() {
	x, rnd, g, now, counts := m.x, m.rnd, m.g, m.now, m.counts
	for k := 0; k < 3000; k++ {
		req := m.reqs[rnd.IntN(len(m.reqs))]
		at := between(rnd, now.AddDate(0, -3, 0), now)
		var read any
		if k%4 > 0 {
			read = at
		}
		g.add("notifications", notifCols, x.tenant, db.NewID(), x.admin, req.id, "comment", `{"excerpt":"Nuovo commento"}`, read, at)
		counts["notifiche"]++
	}
}

// finalizeSpaces aggiorna i numeratori degli spazi, l'appartenenza dell'amministratore ai team valutatori e lo stato degli sprint.
func (m *moduleSeeder) finalizeSpaces() error {
	x, r, now := m.x, m.r, m.now
	// Numeratori degli spazi, appartenenza dell'amministratore ai team valutatori (inbox delle
	// valutazioni e dei requisiti) e sprint: chiusi quelli passati, attivo quello di oggi.
	if _, err := m.d.Owner.Exec(m.ctx, "update spaces set next_number = $2 where id = $1", x.space, m.next); err != nil {
		return err
	}
	for i, sp := range r.spaces {
		if _, err := m.d.Owner.Exec(m.ctx, "update spaces set next_number = (select coalesce(max(number), 0) + 1 from elements where space_id = $1 and number < 1000000000) where id = $1", sp); err != nil {
			return err
		}
		for _, s := range r.sprints[i] {
			name, started, closed := "Pianificato", any(nil), any(nil)
			switch {
			case s.end.Add(24 * time.Hour).Before(now):
				name, started, closed = "Chiuso", s.start, s.end
			case !s.start.After(now):
				name, started = "Attivo", s.start
			}
			ss := m.st("sprint", name)
			if _, err := m.d.Owner.Exec(m.ctx, `update elements set state_id = $2, resolved_at = $3 where id = $1`, s.id, ss.id, closed); err != nil {
				return err
			}
			if _, err := m.d.Owner.Exec(m.ctx, `update ext_sprint set started_at = $2, closed_at = $3 where element_id = $1`, s.id, started, closed); err != nil {
				return err
			}
		}
	}
	if _, err := m.d.Owner.Exec(m.ctx, `insert into unit_members (tenant_id, unit_id, member_id)
		select $1, u.id, $2 from org_units u where u.tenant_id = $1
		  and exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id) on conflict do nothing`, x.tenant, x.admin); err != nil {
		return err
	}
	return nil
}

func loadRequests(ctx context.Context, d *db.DB, x *ids) ([]request, error) {
	rows, err := d.Owner.Query(ctx, `select e.id, e.title, o.name, e.created_at from elements e join options o on o.id = e.state_id
		where e.tenant_id = $1 and e.type_id = $2 order by e.number`, x.tenant, x.typ)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (request, error) {
		var q request
		err := r.Scan(&q.id, &q.title, &q.state, &q.created)
		q.title = strings.TrimSpace(q.title)
		return q, err
	})
}
