package engine

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Proposte di aggiornamento dei processi di partenza (seconda ondata di correzioni di usabilità).
//
// I pacchetti di partenza hanno imparato a tornare indietro: «Riprendi» torna alla fase da cui
// l'elemento era stato sospeso, lo sprint chiuso si riapre, l'incidente chiuso si riapre, il documento
// obsoleto torna bozza, la richiesta già presa in carico si ritira su domanda del richiedente, l'avvio
// dell'esecuzione chiede conferma. Le organizzazioni nuove li hanno subito; quelle che esistono già li
// ricevono come proposta, mai imposta, come «Riprendi» (riprendi.go): chi può configurare il processo
// la vede sull'elemento che ne ha bisogno e la applica con un clic (una versione nuova del processo, gli
// elementi di quella fase passano alla versione nuova); gli altri sanno a chi chiederla. Un processo che
// il tenant ha cambiato a modo suo (fasi rinominate o tolte) non riceve la proposta.

// Chiavi delle proposte (i testi sono dell'interfaccia).
const (
	ProposalResumeBack   = "riprendi_da_dove_era"
	ProposalConfirmStart = "conferma_avvio"
	ProposalWithdrawAsk  = "ritiro_su_richiesta"
	ProposalReopenInc    = "riapri_incidente"
	ProposalCancelInc    = "annulla_in_gestione"
	ProposalReopenSprint = "riapri_sprint"
	ProposalRestoreDraft = "ripristina_bozza"
	// ProposalCancelSprint: uno sprint avviato per errore si annulla (quinta ondata).
	ProposalCancelSprint = "annulla_sprint_attivo"
	// ProposalStartNoBudget: l'avvio del progetto nato da zero, senza richieste né budget, non avvisa
	// più «budget non approvato» (verifica di usabilità): il controllo vale solo per chi un budget ce l'ha.
	ProposalStartNoBudget = "avvio_senza_budget"
)

// ProcessProposal è una proposta per il processo dell'elemento.
type ProcessProposal struct {
	Key         string   `json:"key"`
	ProcessKey  string   `json:"process_key"`
	ProcessName string   `json:"process_name"`
	Phase       string   `json:"phase"` // la fase in cui si trova l'elemento
	Label       string   `json:"label"` // il passaggio aggiunto o cambiato
	To          string   `json:"to"`    // dove porta (per «Riprendi», la fase di riserva)
	Roles       []string `json:"roles"` // chi potrà usarlo (vuoto = chi può modificare l'elemento)
	// Ready: la versione in vigore ce l'ha già; manca solo portare gli elementi della fase sulla versione nuova.
	Ready bool `json:"ready"`
	// CanEnable: chi guarda può configurare il processo; gli altri lo chiedono ai responsabili.
	CanEnable bool     `json:"can_enable"`
	Owners    []string `json:"owners"`
}

// ProposalResult è l'esito dell'applicazione.
type ProposalResult struct {
	Proposal ProcessProposal `json:"proposal"`
	Version  int             `json:"version"`
	Moved    int             `json:"moved"`
}

// processPatch è un miglioramento del pacchetto di partenza.
type processPatch struct {
	key     string
	process string   // chiave del processo (come nel pacchetto di partenza)
	phases  []string // fasi in cui la proposta serve (l'elemento deve essere lì per vederla)
	// adminOnly: la proposta non cambia il lavoro di chi non configura il processo; agli altri non si mostra.
	adminOnly bool
	from      string // la fase da cui parte il passaggio interessato
	label     string // etichetta del passaggio nel pacchetto di partenza
	// kind: add = aggiunge il passaggio del pacchetto; back = il passaggio da «from» torna da dove
	// era arrivato; confirm = il passaggio chiede conferma; extend = il passaggio parte anche da «from»;
	// gate = il controllo «gate» del passaggio prende la condizione del pacchetto, se ha ancora «oldCond».
	kind    string
	gate    string
	oldCond string
}

var processPatches = []processPatch{
	{key: ProposalResumeBack, process: "demand_standard", phases: []string{"Sospesa"}, from: "Sospesa", label: "Riprendi il lavoro", kind: "back"},
	{key: ProposalWithdrawAsk, process: "demand_standard", phases: []string{"Triage", "Valutazione", "Prioritizzazione"}, adminOnly: true, from: "Triage", label: "Ritira", kind: "add"},
	{key: ProposalConfirmStart, process: "demand_standard", phases: []string{"Pianificazione"}, adminOnly: true, from: "Pianificazione", label: "Avvia l'esecuzione", kind: "confirm"},
	{key: ProposalResumeBack, process: "project_standard", phases: []string{"Sospeso"}, from: "Sospeso", label: "Riprendi il lavoro", kind: "back"},
	{key: ProposalConfirmStart, process: "project_standard", phases: []string{"In pianificazione"}, adminOnly: true, from: "In pianificazione", label: "Avvia l'esecuzione", kind: "confirm"},
	{key: ProposalStartNoBudget, process: "project_standard", phases: []string{"In pianificazione"}, adminOnly: true, from: "In pianificazione", label: "Avvia l'esecuzione",
		kind: "gate", gate: "budget_avvio", oldCond: "budget_approvato: >0"},
	{key: ProposalReopenInc, process: "incident_standard", phases: []string{"Chiuso"}, from: "Chiuso", label: "Riapri l'incidente", kind: "add"},
	{key: ProposalCancelInc, process: "incident_standard", phases: []string{"In gestione"}, adminOnly: true, from: "In gestione", label: "Annulla", kind: "extend"},
	{key: ProposalReopenSprint, process: "sprint_standard", phases: []string{"Chiuso"}, from: "Chiuso", label: "Riapri lo sprint", kind: "add"},
	{key: ProposalCancelSprint, process: "sprint_standard", phases: []string{"Attivo"}, adminOnly: true, from: "Attivo", label: "Annulla", kind: "extend"},
	{key: ProposalRestoreDraft, process: "page_controlled", phases: []string{"Obsoleta"}, from: "Obsoleta", label: "Ripristina come bozza", kind: "add"},
}

func eqFold(a string) func(string) bool {
	return func(b string) bool { return strings.EqualFold(a, b) }
}

// starterTransition è il passaggio del pacchetto di partenza (per etichetta), come lo conosce il motore.
//
// Più passaggi possono avere la stessa etichetta («Ritira» da Bozza e «Ritira» da Triage): si preferisce
// quello che parte da «from»; se nessuno parte di lì, il primo con quel nome.
func (s *Service) starterTransition(process, label, from string) (Transition, bool) {
	s.editor.mu.RLock()
	defer s.editor.mu.RUnlock()
	var found Transition
	ok := false
	for _, b := range s.editor.starters {
		if b.Key != process || b.Definition == nil {
			continue
		}
		for _, t := range b.Definition.Transitions {
			if t.System || t.Label != label {
				continue
			}
			t.From = slices.Clone(t.From)
			t.Roles = slices.Clone(t.Roles)
			t.Gates = slices.Clone(t.Gates)
			if from != "" && slices.ContainsFunc(t.From, eqFold(from)) {
				return t, true
			}
			if !ok {
				found, ok = t, true
			}
		}
	}
	return found, ok
}

// starterGate è il controllo del pacchetto di partenza (per chiave), come lo conosce il motore.
func (s *Service) starterGate(process, key string) (Gate, bool) {
	s.editor.mu.RLock()
	defer s.editor.mu.RUnlock()
	for _, b := range s.editor.starters {
		if b.Key != process || b.Definition == nil {
			continue
		}
		if g, ok := b.Definition.gate(key); ok {
			return g, true
		}
	}
	return Gate{}, false
}

// exitFrom è l'indice del primo passaggio (non di sistema) dalla fase verso «to» (vuoto = qualunque).
func exitFrom(w *Workflow, from, to string) int {
	return slices.IndexFunc(w.Transitions, func(t Transition) bool {
		return !t.System && slices.ContainsFunc(t.From, eqFold(from)) && (to == "" || strings.EqualFold(t.To, to))
	})
}

// resumeFrom è l'indice del passaggio (non di sistema) che dalla fase riporta al lavoro: verso una fase
// che non è finale né fuori percorso (per esempio «Riprendi» da Sospesa, non «Annulla»).
func resumeFrom(w *Workflow, from string) int {
	return slices.IndexFunc(w.Transitions, func(t Transition) bool {
		if t.System || !slices.ContainsFunc(t.From, eqFold(from)) {
			return false
		}
		ph, ok := findPhase(w, t.To)
		return ok && !ph.OffPath && ph.Category != "done" && ph.Category != "cancelled"
	})
}

// needed dice se la definizione non ha ancora il miglioramento (e le fasi che servono ci sono).
func (s *Service) patchNeeded(w *Workflow, p processPatch) bool {
	if _, ok := findPhase(w, p.from); !ok {
		return false
	}
	st, ok := s.starterTransition(p.process, p.label, p.from)
	if !ok {
		return false
	}
	if _, ok := findPhase(w, st.To); !ok {
		return false
	}
	switch p.kind {
	case "add":
		return exitFrom(w, p.from, st.To) < 0
	case "back":
		i := resumeFrom(w, p.from)
		return i < 0 || !w.Transitions[i].Back
	case "confirm":
		i := exitFrom(w, p.from, st.To)
		return i >= 0 && w.Transitions[i].Confirm == ""
	case "extend":
		return exitFrom(w, p.from, st.To) < 0
	case "gate":
		i := exitFrom(w, p.from, st.To)
		g, ok := w.gate(p.gate)
		sg, ok2 := s.starterGate(p.process, p.gate)
		return i >= 0 && ok && ok2 && slices.Contains(w.Transitions[i].Gates, p.gate) &&
			strings.TrimSpace(g.Condition) == p.oldCond && strings.TrimSpace(sg.Condition) != p.oldCond
	}
	return false
}

// patchApply porta il miglioramento nella definizione; restituisce il passaggio come risulta.
func (s *Service) patchApply(w *Workflow, p processPatch) Transition {
	st, _ := s.starterTransition(p.process, p.label, p.from)
	// Il passaggio del pacchetto, adattato al processo del tenant: solo fasi e gate che esistono.
	fit := func(t Transition) Transition {
		t.From = slices.DeleteFunc(t.From, func(f string) bool { _, ok := findPhase(w, f); return f != "*" && !ok })
		t.Gates = slices.DeleteFunc(t.Gates, func(g string) bool { _, ok := w.gate(g); return !ok })
		return t
	}
	switch p.kind {
	case "add":
		t := fit(st)
		w.Transitions = append(w.Transitions, t)
		return t
	case "back":
		roles := resumeRoles(w, p.from)
		if i := resumeFrom(w, p.from); i >= 0 {
			t := &w.Transitions[i]
			t.Back = true
			if len(roles) > 0 {
				t.Roles = roles
			} else {
				t.Roles = nil
			}
			return *t
		}
		t := fit(st)
		t.Roles = roles
		if len(roles) == 0 {
			t.Roles = nil
		}
		w.Transitions = append(w.Transitions, t)
		return t
	case "confirm":
		i := exitFrom(w, p.from, st.To)
		w.Transitions[i].Confirm = st.Confirm
		return w.Transitions[i]
	case "gate":
		sg, _ := s.starterGate(p.process, p.gate)
		for j := range w.Gates {
			if w.Gates[j].Key == p.gate {
				w.Gates[j].Condition = sg.Condition
			}
		}
		return w.Transitions[exitFrom(w, p.from, st.To)]
	case "extend":
		// Il passaggio verso la stessa fase da un'altra partenza (es. «Annulla» da Rilevato): parte anche da qui.
		i := slices.IndexFunc(w.Transitions, func(t Transition) bool {
			return !t.System && strings.EqualFold(t.To, st.To) && t.When == "" && !slices.Contains(t.From, "*")
		})
		if i >= 0 {
			w.Transitions[i].From = append(w.Transitions[i].From, p.from)
			return w.Transitions[i]
		}
		t := fit(st)
		w.Transitions = append(w.Transitions, t)
		return t
	}
	return st
}

// processOfVersion: id, chiave, nome del processo della versione e id della versione in vigore.
func processOfVersion(ctx context.Context, tx pgx.Tx, versionID string) (id, key, name, curID string, err error) {
	err = tx.QueryRow(ctx, `select p.id, p.key, p.name, coalesce(c.id::text, '')
		from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
		left join process_versions c on c.process_id = p.id and c.status = 'published'
		where v.id = $1`, versionID).Scan(&id, &key, &name, &curID)
	return
}

// ProposalsOf elenca le proposte che servono all'elemento nella fase in cui si trova (vuoto se nessuna).
func (s *Service) ProposalsOf(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) ([]ProcessProposal, error) {
	out := []ProcessProposal{}
	if el.ProcessVersionID == nil {
		return out, nil
	}
	_, key, name, curID, err := processOfVersion(ctx, tx, *el.ProcessVersionID)
	if err != nil || curID == "" {
		return out, err
	}
	var mine, cur *Workflow
	var canEnable bool
	var owners []string
	for _, p := range processPatches {
		if p.process != key || !slices.ContainsFunc(p.phases, eqFold(el.State)) {
			continue
		}
		if mine == nil {
			if mine, err = loadVersion(ctx, tx, *el.ProcessVersionID); err != nil {
				return nil, err
			}
			if cur, err = loadVersion(ctx, tx, curID); err != nil {
				return nil, err
			}
			if canEnable, err = canProcessKey(ctx, tx, actor, key); err != nil {
				return nil, err
			}
			if owners, err = ConfigOwnerNames(ctx, tx, AreaProcesses, KindProcess, key); err != nil {
				return nil, err
			}
			if owners == nil {
				owners = []string{}
			}
		}
		if !s.patchNeeded(mine, p) || (p.adminOnly && !canEnable) {
			continue
		}
		ready := !s.patchNeeded(cur, p)
		if !ready {
			if _, ok := findPhase(cur, el.State); !ok {
				continue // la versione in vigore non ha più questa fase: si decide dal processo
			}
		}
		pr := ProcessProposal{Key: p.key, ProcessKey: key, ProcessName: name, Phase: el.State, Ready: ready, CanEnable: canEnable, Owners: owners}
		var t Transition
		if ready {
			i := resumeFrom(cur, p.from)
			if p.kind != "back" {
				if st, ok := s.starterTransition(p.process, p.label, p.from); ok {
					i = exitFrom(cur, p.from, st.To)
				}
			}
			if i >= 0 {
				t = cur.Transitions[i]
			}
		} else {
			raw, _ := json.Marshal(cur)
			w, err := DecodeDefinition(raw)
			if err != nil {
				return nil, err
			}
			t = s.patchApply(w, p)
		}
		pr.Label, pr.To, pr.Roles = t.Label, t.To, append([]string{}, t.Roles...)
		out = append(out, pr)
	}
	return out, nil
}

// ApplyProposal applica la proposta al processo dell'elemento: una versione nuova (se la versione in
// vigore non ce l'ha già) e gli elementi della fase passano sulla versione in vigore. Solo per chi può
// configurare il processo; non tocca un processo con una bozza aperta, per non pubblicare il lavoro di altri.
func (s *Service) ApplyProposal(ctx context.Context, tx pgx.Tx, actor Actor, ref, key string) (*ProposalResult, error) {
	if err := requireProcessAny(ctx, tx, actor); err != nil {
		return nil, err
	}
	el, err := s.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	list, err := s.ProposalsOf(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(list, func(p ProcessProposal) bool { return p.Key == key })
	if i < 0 {
		return nil, invalidCode("validation.process.proposal_not_needed", "key", "la proposta non serve a questo elemento")
	}
	o := list[i]
	if !o.CanEnable {
		return nil, ErrForbidden
	}
	pi, err := s.GetProcess(ctx, tx, actor, o.ProcessKey)
	if err != nil {
		return nil, err
	}
	if pi.Draft != nil {
		return nil, invalidCode("validation.process.resume_draft_open", "process", "il processo ha una bozza aperta: pubblicala o scartala, poi riprova")
	}
	var patch processPatch
	for _, p := range processPatches {
		if p.key == key && p.process == o.ProcessKey {
			patch = p
		}
	}
	res := &ProposalResult{Proposal: o}
	rule := TransitionRule{Phases: map[string]string{}}
	for _, ph := range patch.phases {
		rule.Phases[ph] = ModeAuto
	}
	if !o.Ready {
		raw, _ := json.Marshal(pi.Current)
		w, err := DecodeDefinition(raw)
		if err != nil {
			return nil, err
		}
		s.patchApply(w, patch)
		def, _ := json.Marshal(w)
		notes := "Aggiornamento del pacchetto di partenza: «" + o.Label + "» (" + o.Phase + " → " + o.To + ")"
		if _, err := s.SaveDraft(ctx, tx, actor, pi.ID, def, notes); err != nil {
			return nil, err
		}
		pub, _, err := s.PublishWith(ctx, tx, actor, pi.ID, PublishInput{Notes: notes, Transition: &rule})
		if err != nil {
			return nil, err
		}
		for _, v := range pub.Versions {
			if v.Status == "published" {
				res.Version = v.Number
			}
		}
	} else {
		var curID string
		if err := tx.QueryRow(ctx, "select id, number from process_versions where process_id = $1 and status = 'published'", pi.ID).Scan(&curID, &res.Version); err != nil {
			return nil, err
		}
		_, typeID, err := resolveProcess(ctx, tx, pi.ID)
		if err != nil {
			return nil, err
		}
		if _, err := s.applyTransition(ctx, tx, actor, pi.ID, typeID, curID, res.Version, rule); err != nil {
			return nil, err
		}
	}
	if err := tx.QueryRow(ctx, `select count(*) from elements e join process_versions v on v.id = e.process_version_id
		join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where v.process_id = $1 and v.status = 'published' and lower(o.name) = any($2)`,
		pi.ID, lowerNames(patch.phases)).Scan(&res.Moved); err != nil {
		return nil, err
	}
	err = auditProcess(ctx, tx, actor, "process.proposal.apply", pi.ID, map[string]any{
		"proposal": key, "phase": o.Phase, "label": o.Label, "to": o.To, "version": res.Version, "element": el.Key})
	return res, err
}

func lowerNames(in []string) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = strings.ToLower(v)
	}
	return out
}
