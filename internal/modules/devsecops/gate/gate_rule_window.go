package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/i18n"
)

func (s *Service) ruleWindow(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p WindowParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := g.now.In(loc)
	today := now.Format(time.DateOnly)
	// Il change del rilascio, se serve: la sua classe e la sua finestra.
	var ci *plan.ChangeInfo
	if g.in.Change != "" && (p.UseChangeWindow || p.EmergencyIgnoresWindow || p.EmergencyIgnoresBlackout) {
		if ci, err = plan.LoadChangeInfo(ctx, tx, g.in.Change); err != nil {
			return nil, err
		}
	}
	// Blocchi della regola e blocchi condivisi dell'organizzazione.
	shared, err := plan.SharedBlackouts(ctx, tx, g.env, today)
	if err != nil {
		return nil, err
	}
	blocked, extra := blackoutReason(g, r, p, ci, shared, today)
	if blocked != nil {
		return blocked, nil
	}
	if ci.Authorized() {
		out, err := s.changeWindowReason(ctx, tx, g, r, p, ci, loc, now, extra)
		if out != nil || err != nil {
			return out, err
		}
	}
	return []GateReason{s.recurringReason(g, r, plan.WindowSpec{Days: p.Days, From: p.From, To: p.To, Timezone: p.Timezone}, "", now, extra)}, nil
}

// blackoutReason boccia il rilascio se oggi cade in un blocco. Per un'emergenza
// che ignora i blocchi restituisce invece la nota da aggiungere al motivo finale.
func blackoutReason(g *GateCtx, r GateRule, p WindowParams, ci *plan.ChangeInfo, shared []plan.BlackoutPeriod, today string) (blocked []GateReason, extra string) {
	for _, b := range append(slices.Clone(p.Blackouts), shared...) {
		if today >= b.From && today <= b.To {
			l := b.Label
			if l == "" {
				l = "blocco dei rilasci"
			}
			if p.EmergencyIgnoresBlackout && ci.Emergency() {
				extra = fmt.Sprintf(" Il blocco dei rilasci (%s) non vale per l'emergenza.", l)
				continue
			}
			return []GateReason{g.Reason(r, "fail", fmt.Sprintf("Oggi c'è un blocco dei rilasci: %s (dal %s al %s).", l, DayIT(b.From), DayIT(b.To)), "")}, extra
		}
	}
	return nil, extra
}

// changeWindowReason valuta la finestra del change autorizzato (o del suo modello
// standard); nil se il change non decide e vale la finestra della regola.
func (s *Service) changeWindowReason(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule, p WindowParams, ci *plan.ChangeInfo, loc *time.Location, now time.Time, extra string) ([]GateReason, error) {
	url := ""
	if ci.Auth.ElementID != nil {
		if ref, err := s.elementRefByID(ctx, tx, *ci.Auth.ElementID); err == nil {
			url = ref.URL
		}
	}
	if p.EmergencyIgnoresWindow && ci.Emergency() {
		return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Il change %s è un'emergenza autorizzata: la finestra di rilascio non si applica.", ci.Auth.Number)+extra, url)}, nil
	}
	if p.UseChangeWindow && ci.Sched.HasWindow() {
		win := plan.WindowSpanText(ci.Sched.Start.In(loc), ci.Sched.End.In(loc))
		at := g.now
		if !at.Before(*ci.Sched.Start) && at.Before(*ci.Sched.End) {
			return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Dentro la finestra autorizzata del change %s (%s).", ci.Auth.Number, win)+extra, url)}, nil
		}
		return []GateReason{g.Reason(r, "fail", fmt.Sprintf("Fuori dalla finestra autorizzata del change %s (%s): sono le %s.", ci.Auth.Number, win, now.Format("15:04")), url)}, nil
	}
	// Un change standard senza finestra propria segue quella del suo modello, se il modello ne ha una.
	if p.UseChangeWindow && ci.Sched.Class == plan.ChangeClassStandard && ci.Sched.Model != "" && plan.ModelWindow != nil {
		spec, err := plan.ModelWindow(ctx, tx, ci.Sched.Model)
		if err != nil {
			return nil, err
		}
		if spec != nil {
			return []GateReason{s.recurringReason(g, r, *spec, ci.Sched.Model, now, extra)}, nil
		}
	}
	return nil, nil
}

// recurringReason valuta una finestra ricorrente (giorni e ore) sull'istante dato, già nel fuso della finestra.
// Con model è la finestra di un modello standard.
func (s *Service) recurringReason(g *GateCtx, r GateRule, w plan.WindowSpec, model string, now time.Time, extra string) GateReason {
	if loc, err := time.LoadLocation(w.Timezone); err == nil {
		now = now.In(loc)
	}
	wd := int(now.Weekday())
	if wd == 0 {
		wd = 7
	}
	desc := windowText(WindowParams{Days: w.Days, From: w.From, To: w.To, Timezone: w.Timezone})
	if len(w.Days) > 0 && !slices.Contains(w.Days, wd) {
		if model != "" {
			return g.Reason(r, "fail", fmt.Sprintf("Fuori dalla finestra del modello standard %s (%s): oggi è %s.", model, desc, plan.DayNames[wd]), "")
		}
		return g.Reason(r, "fail", fmt.Sprintf("Fuori dalla finestra di rilascio (%s): oggi è %s.", desc, plan.DayNames[wd]), "")
	}
	from, _ := time.Parse("15:04", w.From)
	to, _ := time.Parse("15:04", w.To)
	cur := now.Hour()*60 + now.Minute()
	a, b := from.Hour()*60+from.Minute(), to.Hour()*60+to.Minute()
	ok := cur >= a && cur < b
	if a > b { // finestra a cavallo della mezzanotte
		ok = cur >= a || cur < b
	}
	if a == b { // dalle 00:00 alle 00:00: tutto il giorno
		ok = true
	}
	switch {
	case !ok && model != "":
		return g.Reason(r, "fail", fmt.Sprintf("Fuori dalla finestra del modello standard %s (%s): sono le %s.", model, desc, now.Format("15:04")), "")
	case !ok:
		return g.Reason(r, "fail", fmt.Sprintf("Fuori dalla finestra di rilascio (%s): sono le %s.", desc, now.Format("15:04")), "")
	case model != "":
		return g.Reason(r, "pass", fmt.Sprintf("Dentro la finestra del modello standard %s (%s).", model, desc)+extra, "")
	}
	return g.Reason(r, "pass", fmt.Sprintf("Dentro la finestra di rilascio (%s).", desc)+extra, "")
}

// DayIT riscrive una data AAAA-MM-GG nel formato GG/MM/AAAA; se non è una data valida restituisce il testo
// invariato.
func DayIT(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	return t.Format("02/01/2006")
}

func windowText(p WindowParams) string {
	days := "tutti i giorni"
	if len(p.Days) > 0 && len(p.Days) < 7 {
		names := make([]string, len(p.Days))
		for i, d := range p.Days {
			names[i] = plan.DayNames[d]
		}
		days = strings.Join(names, ", ")
		if len(p.Days) > 2 {
			contiguous := true
			for i := 1; i < len(p.Days); i++ {
				contiguous = contiguous && p.Days[i] == p.Days[i-1]+1
			}
			if contiguous {
				days = plan.DayNames[p.Days[0]] + "–" + plan.DayNames[p.Days[len(p.Days)-1]]
			}
		}
	}
	return fmt.Sprintf("%s %s–%s, %s", days, p.From, p.To, p.Timezone)
}

func (s *Service) ruleCondition(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p conditionParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	cond, err := engine.ParseCondition(p.When)
	if err != nil {
		return nil, err
	}
	el, link, what := g.appEl, g.app.URL, "l'applicazione "+g.app.Key
	if p.On == "request" {
		if g.reqEl == nil {
			return []GateReason{g.Reason(r, "fail", "La condizione riguarda la richiesta, ma nessuna richiesta è collegata al rilascio.", "")}, nil
		}
		el, link, what = g.reqEl, g.req.URL, "la richiesta "+g.req.Key
	}
	facts, err := s.Eng.ElementFacts(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	label := r.Label
	if cond.Eval(facts) {
		if label == "" {
			label = "La condizione è vera per " + what
		}
		return []GateReason{g.Reason(r, "pass", label+".", link)}, nil
	}
	// La condizione a parole, con i nomi dei dati, non le chiavi («production_critical_cves: 0»).
	when := p.When
	if names, err := s.Eng.FactNames(ctx, tx, el.TypeKey); err == nil {
		when = cond.Phrase(names)
	}
	msg := fmt.Sprintf("La condizione «%s» non è vera per %s.", when, what)
	if label != "" {
		msg = fmt.Sprintf("%s: non soddisfatta per %s (serve che %s).", label, what, when)
	}
	return []GateReason{g.Reason(r, "fail", msg, link)}, nil
}

func (s *Service) ruleChecks(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p checksParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	// Nei motivi il nome del controllo («Segreti nel codice»), non la chiave della pipeline («secrets»).
	names, err := controlNames(ctx, tx, i18n.Lang(ctx))
	if err != nil {
		return nil, err
	}
	link := s.elementLinkOf("application", g.app.Key, "production")
	if len(g.svcIDs) == 0 {
		return []GateReason{g.Reason(r, "fail", "Nessun servizio dell'applicazione è sulla pipeline: nessun esito dei controlli.", link)}, nil
	}
	out := []GateReason{}
	for _, id := range g.svcIDs {
		if p.RequireCommit && (len(g.svcIDs) != 1 || g.in.Commit == "") {
			return []GateReason{g.Reason(r, "fail", "Indica il servizio e il commit da verificare.", link)}, nil
		}
		reason, err := serviceChecksReason(ctx, tx, g, r, p, names, id, link)
		if err != nil {
			return nil, err
		}
		out = append(out, reason)
	}
	return collapse(g, r, out), nil
}

// serviceChecksReason valuta l'ultima esecuzione dei controlli di un servizio e
// ne registra l'evidenza.
func serviceChecksReason(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule, p checksParams, names func([]string) []string, id, link string) (GateReason, error) {
	run, err := latestCheckRun(ctx, tx, id, g.in.Commit)
	if errors.Is(err, pgx.ErrNoRows) {
		return g.Reason(r, "fail", "Nessun esito dei controlli per "+g.svcName[id]+commitText(g.in.Commit)+".", link), nil
	}
	if err != nil {
		return GateReason{}, err
	}
	raw, commit, at := run.Checks, run.Commit, run.At
	hash := sha256.Sum256(raw)
	g.evidence = append(g.evidence, run.ID+"|"+at.UTC().Format(time.RFC3339Nano)+"|"+hex.EncodeToString(hash[:]))
	if at.After(g.now.Add(time.Minute)) || p.MaxAgeDays > 0 && at.Before(g.now.Add(-time.Duration(p.MaxAgeDays)*24*time.Hour)) {
		return g.Reason(r, "fail", "La data dei controlli è futura o supera il limite consentito.", link), nil
	}
	var checks []contract.CheckResult
	_ = json.Unmarshal(raw, &checks)
	missing := []string{}
	for _, name := range p.Names {
		ok := false
		for _, c := range checks {
			if strings.EqualFold(c.Name, name) && c.Outcome == "passed" && c.Skip == nil && c.Mode != "off" {
				ok = true
			}
		}
		if !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return g.Reason(r, "fail", fmt.Sprintf("%s (%s): controlli non superati o non eseguiti: %s.", g.svcName[id], vulns.Short(commit), strings.Join(names(missing), ", ")), link), nil
	}
	return g.Reason(r, "pass", fmt.Sprintf("%s (%s): superati %s.", g.svcName[id], vulns.Short(commit), strings.Join(names(p.Names), ", ")), link), nil
}

// latestCheckRun legge l'ultima esecuzione dei controlli del servizio; con un commit indicato, l'ultima di quel commit.
// Senza commit si preferisce l'esecuzione che non viene da una pull request.
func latestCheckRun(ctx context.Context, tx pgx.Tx, serviceID, commit string) (gatesql.LatestCheckRunRow, error) {
	q := gatesql.New(tx)
	if commit == "" {
		return q.LatestCheckRun(ctx, serviceID)
	}
	row, err := q.CheckRunByCommit(ctx, gatesql.CheckRunByCommitParams{ServiceID: serviceID, Commit: commit})
	return gatesql.LatestCheckRunRow(row), err
}

func commitText(c string) string {
	if c == "" {
		return ""
	}
	return " (commit " + vulns.Short(c) + ")"
}
