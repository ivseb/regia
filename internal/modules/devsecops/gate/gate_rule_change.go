package gate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/plan"
)

func (s *Service) ruleChange(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p changeParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	ca, err := plan.ChangeAuthorization(ctx, tx, g.in.Change)
	if err != nil {
		return nil, err
	}
	run := &changeRuleRun{s: s, ctx: ctx, tx: tx, g: g, r: r, p: p, ca: ca}
	if out, err := run.authorizationScope(); out != nil || err != nil {
		return out, err
	}
	if p.ServiceNow != "" {
		var err error
		if run.sn, err = serviceNowChange(ctx, tx, g); err != nil {
			return nil, err
		}
	}
	run.snOK = run.sn != nil && run.sn.approval == "approved" && run.sn.state != "4"
	if out := run.serviceNowOutcome(); out != nil {
		return out, nil
	}
	// Il change autorizzato in Regia (processo del change o modello standard) basta da solo:
	// correttivi ed emergenze non hanno una richiesta di demand e non devono passare con un override.
	if ca.Authorized() {
		return run.authorizedOutcome()
	}
	if g.req == nil {
		return run.withoutRequestOutcome(), nil
	}
	return run.requestPhaseOutcome(), nil
}

// changeRuleRun tiene i valori condivisi dai passi della regola sul change.
type changeRuleRun struct {
	s    *Service
	ctx  context.Context
	tx   pgx.Tx
	g    *GateCtx
	r    GateRule
	p    changeParams
	ca   *plan.ChangeAuth
	sn   *snChange
	snOK bool
}

// authorizationScope boccia il change se il perimetro è cambiato o se il rilascio ne esce.
func (c *changeRuleRun) authorizationScope() ([]GateReason, error) {
	g, r, ca := c.g, c.r, c.ca
	if ca != nil && ca.Review != "" {
		return []GateReason{g.Reason(r, "fail", "Perimetro del change modificato. Serve una nuova autorizzazione.", "")}, nil
	}
	if ca.Authorized() && ca.Revision > 0 {
		var svc string
		if len(g.svcIDs) == 1 {
			svc = g.svcIDs[0]
		}
		// La revisione viene dal database, non dalla richiesta.
		allowed, err := gatesql.New(c.tx).ChangeScopeAllowed(c.ctx, gatesql.ChangeScopeAllowedParams{ChangeID: ca.ID, Revision: int32(ca.Revision), AppID: g.AppID,
			ServiceID: svc, Version: g.in.Version, Env: g.env, Digest: g.in.Digest, Probe: g.in.Prova})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if !allowed {
			return []GateReason{g.Reason(r, "fail", "Applicazione, servizio, versione, impronta o ambiente fuori dal perimetro autorizzato del change.", "")}, nil
		}
	}
	return nil, nil
}

// serviceNowOutcome decide in base all'approvazione di ServiceNow; nil se non decide.
func (c *changeRuleRun) serviceNowOutcome() []GateReason {
	g, r, p, sn := c.g, c.r, c.p, c.sn
	switch p.ServiceNow {
	case SNApprovalAccept:
		if c.snOK {
			return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Il change %s è approvato in ServiceNow.", sn.number), sn.url)}
		}
		if sn != nil && sn.approval == "rejected" {
			return []GateReason{g.Reason(r, "fail", fmt.Sprintf("Il change %s è stato rifiutato in ServiceNow.", sn.number), sn.url)}
		}
	case SNApprovalRequire:
		if !c.snOK {
			return []GateReason{g.Reason(r, "fail", sn.why(g.in.Change), sn.link())}
		}
		if len(p.Phases) == 0 || g.req == nil {
			return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Il change %s è approvato in ServiceNow.", sn.number), sn.url)}
		}
	}
	return nil
}

// authorizedMessage descrive come il change è stato autorizzato.
func (c *changeRuleRun) authorizedMessage() (string, error) {
	ca := c.ca
	day := ca.AuthorizedAt.Format("02/01/2006")
	msg := fmt.Sprintf("Il change %s è autorizzato (%s, il %s).", ca.Number, plan.ChangeViaLabel(ca.Via), day)
	switch {
	case ca.Ref == "amministratore" && ca.Via == plan.ChangeViaOwner:
		msg = fmt.Sprintf("Il change %s è autorizzato d’ufficio dall’amministratore (revisione %d, il %s).", ca.Number, ca.Revision, day)
	case ca.Ref != "" && ca.Via == plan.ChangeViaStandard:
		// Il riferimento del modello standard è il suo codice: si legge.
		msg = fmt.Sprintf("Il change %s è autorizzato (%s: %s, il %s).", ca.Number, plan.ChangeViaLabel(ca.Via), ca.Ref, day)
	case ca.AuthorizedBy != nil:
		// Il riferimento di una decisione è un identificativo interno: si dice chi ha approvato.
		who, err := gatesql.New(c.tx).MemberNameOrEmpty(c.ctx, *ca.AuthorizedBy)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		if who != "" {
			msg = fmt.Sprintf("Il change %s è autorizzato (%s, approvato da %s, il %s).", ca.Number, plan.ChangeViaLabel(ca.Via), who, day)
		}
	}
	return msg, nil
}

// authorizedOutcome è l'esito di un change autorizzato in Regia.
func (c *changeRuleRun) authorizedOutcome() ([]GateReason, error) {
	g, r, ca := c.g, c.r, c.ca
	msg, err := c.authorizedMessage()
	if err != nil {
		return nil, err
	}
	link := ""
	if ca.ElementID != nil {
		ref, err := c.s.elementRefByID(c.ctx, c.tx, *ca.ElementID)
		if err != nil {
			return nil, err
		}
		link = ref.URL
		// Le condizioni poste dal CAB restano da soddisfare: finché una è aperta il gate non passa.
		open, err := plan.OpenCABConditions(c.ctx, c.tx, *ca.ElementID)
		if err != nil {
			return nil, err
		}
		if len(open) > 0 {
			out := []GateReason{g.Reason(r, "pass", msg, link)}
			for _, cond := range open {
				out = append(out, g.Reason(r, "fail", fmt.Sprintf("Condizione del CAB aperta: %s.", cond), link))
			}
			return out, nil
		}
	}
	return []GateReason{g.Reason(r, "pass", msg, link)}, nil
}

// withoutRequestOutcome è l'esito quando il rilascio non ha una richiesta collegata.
func (c *changeRuleRun) withoutRequestOutcome() []GateReason {
	g, r, p, ca := c.g, c.r, c.p, c.ca
	if !p.RequireChange {
		return []GateReason{g.Reason(r, "pass", "Nessuna richiesta di change collegata: la regola non si applica.", "")}
	}
	msg := "Nessun change indicato: indica il numero di change o la richiesta del rilascio."
	switch {
	case ca != nil:
		msg = fmt.Sprintf("Il change %s non è ancora autorizzato.", ca.Number)
		if len(p.Phases) > 0 {
			msg += fmt.Sprintf(" In alternativa serve una richiesta collegata in fase %s.", quoted(p.Phases))
		}
	case g.in.Change != "":
		msg = fmt.Sprintf("Il change %s non è noto a Regia e non è collegato a nessuna richiesta.", g.in.Change)
	}
	if p.ServiceNow == SNApprovalAccept {
		msg += " " + c.sn.why(g.in.Change)
	}
	return []GateReason{g.Reason(r, "fail", msg, c.sn.link())}
}

// requestPhaseOutcome confronta la fase della richiesta collegata con quelle che valgono.
func (c *changeRuleRun) requestPhaseOutcome() []GateReason {
	g, r, p, ca, sn := c.g, c.r, c.p, c.ca, c.sn
	state := g.reqEl.State
	for _, ph := range p.Phases {
		if strings.EqualFold(ph, state) {
			msg := fmt.Sprintf("La richiesta %s è in fase «%s».", g.req.Key, state)
			if c.snOK {
				msg += fmt.Sprintf(" Il change %s è approvato in ServiceNow.", sn.number)
			}
			return []GateReason{g.Reason(r, "pass", msg, g.req.URL)}
		}
	}
	if len(p.Phases) == 0 {
		if p.ServiceNow == "" {
			// Nessuna fase della richiesta vale: serve l'autorizzazione del change.
			msg := "Nessun change indicato: la richiesta da sola non basta, serve un change autorizzato."
			if ca != nil {
				msg = changeOfRequest(ca.Number, g.req.Key, "Il change collegato non è ancora autorizzato.", "Il change %s non è ancora autorizzato.")
			}
			return []GateReason{g.Reason(r, "fail", msg, g.req.URL)}
		}
		return []GateReason{g.Reason(r, "fail", sn.why(g.in.Change), sn.link())}
	}
	msg := fmt.Sprintf("La richiesta %s è in fase «%s»: serve una tra %s.", g.req.Key, state, quoted(p.Phases))
	if ca != nil {
		msg += changeOfRequest(ca.Number, g.req.Key, " In alternativa il change collegato deve essere autorizzato.", " In alternativa il change %s deve essere autorizzato.")
	}
	if p.ServiceNow == SNApprovalAccept {
		msg += " " + sn.why(g.in.Change)
	}
	return []GateReason{g.Reason(r, "fail", msg, g.req.URL)}
}

// changeOfRequest nomina il change di una richiesta. Finché non ha un numero suo porta la chiave della richiesta: scriverla
// come numero farebbe sembrare un change ciò che è una richiesta.
func changeOfRequest(number, request, unnamed, named string) string {
	if number == request {
		return unnamed
	}
	return fmt.Sprintf(named, number)
}

// snChange è la change request di ServiceNow del rilascio (connettore in sola lettura).
type snChange struct{ number, state, approval, url string }

// why spiega perché la change di ServiceNow non basta (sn può essere nil).
func (sn *snChange) why(asked string) string {
	switch {
	case sn == nil && asked == "":
		return "Nessun numero di change: serve per controllare l'approvazione in ServiceNow."
	case sn == nil:
		return fmt.Sprintf("Il change %s non è tra quelli letti da ServiceNow: controlla il numero o la sincronizzazione del connettore.", asked)
	case sn.state == "4":
		return fmt.Sprintf("Il change %s è annullato in ServiceNow.", sn.number)
	case sn.approval == "rejected":
		return fmt.Sprintf("Il change %s è stato rifiutato in ServiceNow.", sn.number)
	case sn.approval == "":
		return fmt.Sprintf("Il change %s non ha ancora un'approvazione in ServiceNow.", sn.number)
	}
	return fmt.Sprintf("Il change %s non è approvato in ServiceNow (approvazione: «%s»).", sn.number, sn.approval)
}

func (sn *snChange) link() string {
	if sn == nil {
		return ""
	}
	return sn.url
}

// ChangeNumbers sono i numeri di change del gate: quello indicato, con gli alias del change di
// Regia, e i change della richiesta.
func ChangeNumbers(ctx context.Context, tx pgx.Tx, g *GateCtx) ([]string, error) {
	var numbers []string
	if n := plan.NormChange(g.in.Change); n != "" {
		numbers = append(numbers, n)
	}
	rows, err := gatesql.New(tx).ChangeNumbers(ctx, gatesql.ChangeNumbersParams{Number: plan.NormChange(g.in.Change), RequestID: g.reqID})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if !slices.Contains(numbers, r.Number) {
			numbers = append(numbers, r.Number)
		}
		for _, a := range r.Aliases {
			if !slices.Contains(numbers, a) {
				numbers = append(numbers, a)
			}
		}
	}
	return numbers, nil
}

// serviceNowChange trova la change di ServiceNow del gate: il numero indicato (con gli
// alias del change di Regia) oppure i change della richiesta. La più aggiornata vince.
func serviceNowChange(ctx context.Context, tx pgx.Tx, g *GateCtx) (*snChange, error) {
	numbers, err := ChangeNumbers(ctx, tx, g)
	if err != nil || len(numbers) == 0 {
		return nil, err
	}
	row, err := gatesql.New(tx).ServiceNowChange(ctx, numbers)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &snChange{number: row.Number, state: row.State, approval: row.Approval, url: row.Url}, nil
}

// ellipsis aggiunge i puntini se clip ha tagliato il testo.
func ellipsis(s string, n int) string {
	if len(strings.TrimSpace(s)) > n {
		return "…"
	}
	return ""
}

func quoted(ss []string) string {
	q := make([]string, len(ss))
	for i, x := range ss {
		q[i] = "«" + x + "»"
	}
	return strings.Join(q, ", ")
}
