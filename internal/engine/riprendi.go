package engine

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
)

// «Riprendi»: una richiesta ritirata (o in un'altra fase di annullamento) per errore torna alla fase
// iniziale. Molti processi non lo prevedono: la fase di annullamento è finale. Chi amministra i processi
// lo abilita dalla richiesta stessa, senza passare dall'editor: il passaggio entra nel processo con una
// nuova versione e le richieste già in quella fase passano alla versione nuova, così lo vedono subito.

// ResumeOffer dice a chi guarda una richiesta annullata che il processo non permette di riprenderla.
type ResumeOffer struct {
	ProcessKey  string `json:"process_key"`
	ProcessName string `json:"process_name"`
	Phase       string `json:"phase"` // la fase di annullamento in cui si trova (es. «Ritirata»)
	To          string `json:"to"`    // dove torna: la fase iniziale del processo
	Label       string `json:"label"` // nome del passaggio («Riprendi»)
	// Roles: chi potrà riprenderla, gli stessi ruoli che possono portarla nella fase (vuoto = chi può modificarla).
	Roles []string `json:"roles"`
	// Ready: la versione in vigore ha già il passaggio; manca solo spostare le richieste di questa fase.
	Ready bool `json:"ready"`
	// CanEnable: chi guarda amministra i processi; gli altri lo chiedono a lui.
	CanEnable bool `json:"can_enable"`
	// Owners: nomi di chi è responsabile del processo; vuoto = l'amministratore.
	Owners []string `json:"owners"`
}

// ResumeResult è l'esito dell'abilitazione.
type ResumeResult struct {
	Offer   ResumeOffer `json:"offer"`
	Version int         `json:"version"` // versione del processo che ora ha il passaggio
	Moved   int         `json:"moved"`   // richieste nella fase passate alla versione nuova
}

func resumeLabel(lang string) string {
	if lang == i18n.En {
		return "Resume"
	}
	return "Riprendi"
}

// leavesPhase dice se la definizione ha un passaggio che esce dalla fase.
func leavesPhase(w *Workflow, phase string) bool {
	return slices.ContainsFunc(w.Transitions, func(t Transition) bool {
		return slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, phase) })
	})
}

// resumeRoles sono i ruoli dei passaggi (non di sistema) che portano nella fase: chi può ritirare può riprendere.
func resumeRoles(w *Workflow, phase string) []string {
	out := []string{}
	for _, t := range w.Transitions {
		if t.System || !strings.EqualFold(t.To, phase) {
			continue
		}
		if len(t.Roles) == 0 {
			return []string{} // c'è un passaggio aperto a tutti: lo è anche «Riprendi»
		}
		for _, r := range t.Roles {
			if !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	return out
}

// ResumeOfferOf restituisce l'offerta per l'elemento, o nil se non serve: non è in una fase di
// annullamento, non ha un processo, o la sua versione permette già di uscire dalla fase.
func (s *Service) ResumeOfferOf(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) (*ResumeOffer, error) {
	if el.ProcessVersionID == nil || el.StateCategory != "cancelled" {
		return nil, nil
	}
	mine, err := loadVersion(ctx, tx, *el.ProcessVersionID)
	if err != nil {
		return nil, err
	}
	if leavesPhase(mine, el.State) {
		return nil, nil
	}
	o := &ResumeOffer{Phase: el.State, Owners: []string{}}
	var processID, curID string
	err = tx.QueryRow(ctx, `select p.id, p.key, p.name, coalesce(c.id::text, '')
		from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
		left join process_versions c on c.process_id = p.id and c.status = 'published'
		where v.id = $1`, *el.ProcessVersionID).Scan(&processID, &o.ProcessKey, &o.ProcessName, &curID)
	if err != nil {
		return nil, err
	}
	if o.CanEnable, err = canProcessKey(ctx, tx, actor, o.ProcessKey); err != nil {
		return nil, err
	}
	if o.Owners, err = ConfigOwnerNames(ctx, tx, AreaProcesses, KindProcess, o.ProcessKey); err != nil {
		return nil, err
	}
	if curID == "" {
		return nil, nil
	}
	cur, err := loadVersion(ctx, tx, curID)
	if err != nil {
		return nil, err
	}
	if _, ok := findPhase(cur, el.State); !ok {
		return nil, nil // la versione in vigore non ha più questa fase: la migrazione si fa dal processo
	}
	o.To = cur.Initial
	if strings.EqualFold(o.To, el.State) || o.To == "" {
		return nil, nil
	}
	if leavesPhase(cur, el.State) {
		o.Ready = true
		for _, t := range cur.Transitions {
			if slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, el.State) }) {
				o.To, o.Label, o.Roles = t.To, t.Label, append([]string{}, t.Roles...)
				break
			}
		}
		return o, nil
	}
	lang, err := i18n.TenantLang(ctx, tx)
	if err != nil {
		return nil, err
	}
	o.Label, o.Roles = resumeLabel(lang), resumeRoles(cur, el.State)
	return o, nil
}

func findPhase(w *Workflow, name string) (Phase, bool) {
	for _, p := range w.Phases {
		if strings.EqualFold(p.Name, name) {
			return p, true
		}
	}
	return Phase{}, false
}

// EnableResume abilita «Riprendi» per la fase di annullamento in cui si trova l'elemento: aggiunge il
// passaggio al processo con una nuova versione (se non c'è già) e porta sulla versione in vigore le
// richieste ferme in quella fase, che così lo vedono. Solo per chi amministra i processi; non tocca un
// processo con una bozza aperta, per non pubblicare il lavoro di qualcun altro.
func (s *Service) EnableResume(ctx context.Context, tx pgx.Tx, actor Actor, ref string) (*ResumeResult, error) {
	if err := requireProcessAny(ctx, tx, actor); err != nil {
		return nil, err
	}
	el, err := s.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	o, err := s.ResumeOfferOf(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if o == nil {
		return nil, invalidCode("validation.process.resume_not_needed", "ref", "la richiesta non è in una fase di annullamento senza uscita")
	}
	pi, err := s.GetProcess(ctx, tx, actor, o.ProcessKey)
	if err != nil {
		return nil, err
	}
	if pi.Draft != nil {
		return nil, invalidCode("validation.process.resume_draft_open", "process", "il processo ha una bozza aperta: pubblicala o scartala, poi riprova")
	}
	res := &ResumeResult{Offer: *o}
	rule := TransitionRule{Phases: map[string]string{o.Phase: ModeAuto}}
	if !o.Ready {
		raw, _ := json.Marshal(pi.Current)
		w, err := DecodeDefinition(raw)
		if err != nil {
			return nil, err
		}
		t := Transition{From: []string{o.Phase}, To: o.To, Label: o.Label}
		if len(o.Roles) > 0 {
			t.Roles = o.Roles
		}
		w.Transitions = append(w.Transitions, t)
		def, _ := json.Marshal(w)
		notes := "«" + o.Label + "»: " + o.Phase + " → " + o.To
		if _, err := s.SaveDraft(ctx, tx, actor, pi.ID, def, notes); err != nil {
			return nil, err
		}
		// Gli avvisi della validazione non fermano la pubblicazione; gli errori sì (li restituisce come err).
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
		where v.process_id = $1 and v.status = 'published' and lower(o.name) = lower($2)`,
		pi.ID, o.Phase).Scan(&res.Moved); err != nil {
		return nil, err
	}
	err = auditProcess(ctx, tx, actor, "process.resume.enable", pi.ID, map[string]any{
		"phase": o.Phase, "to": o.To, "label": o.Label, "roles": o.Roles, "version": res.Version, "element": el.Key})
	return res, err
}
