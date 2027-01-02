package demand

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand/internal/campaignsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// Una campagna chiusa si può approvare tutta insieme: chi decide firma una volta sola l'elenco di chi è dentro, e quella firma
// vale per i budget e per il passaggio di fase che ognuna chiederebbe per conto suo. È una scelta di chi chiude: senza, ogni
// richiesta segue le regole di tutti.

// Chi decide una campagna: un organo, un gruppo, una persona, oppure chi la sta chiudendo.
const (
	DeciderBody   = "body"
	DeciderGroup  = "group"
	DeciderMember = "member"
	DeciderSelf   = "self"
)

// ApprovalInput: chi decide per tutte le richieste dentro e in quale fase passano dopo.
type ApprovalInput struct {
	Decider string `json:"decider"` // body | group | member | self
	ID      string `json:"id"`      // vuoto con self
	// MoveTo: la fase in cui passano le richieste approvate; vuoto = restano dove sono. Se la fase chiede un'approvazione, vale
	// questa.
	MoveTo string `json:"move_to"`
}

// CampaignApproval è a che punto è l'approvazione unica di una campagna chiusa.
type CampaignApproval struct {
	// Request: la decisione chiesta, con chi deve decidere; nil se ha deciso chi ha chiuso la campagna.
	Request    *approval.RequestView `json:"request"`
	MoveTo     string                `json:"move_to"`
	ApprovedAt *time.Time            `json:"approved_at"`
	ApprovedBy string                `json:"approved_by"`
	// Left: le richieste approvate che non sono andate avanti da sole, con il motivo, finché restano indietro.
	Left []Leftover `json:"left"`
}

// Leftover è una richiesta approvata con la campagna che aspetta ancora qualcosa.
type Leftover struct {
	ElementID string `json:"element_id"`
	Key       string `json:"key"`
	Title     string `json:"title"`
	Reason    string `json:"reason"`
	// Code e Params traducono il motivo, come per gli errori.
	Code   string `json:"code"`
	Params i18n.P `json:"params,omitempty"`
}

// DeciderChoice è un organo che può decidere.
type DeciderChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ApprovalChoices è ciò che serve per chiedere una sola approvazione.
type ApprovalChoices struct {
	Bodies []DeciderChoice `json:"bodies"`
	// Free: chi guarda segue la finanza, quindi può far decidere anche un gruppo, una persona o decidere da sé.
	Free bool `json:"free"`
	// Body: l'organo che decide sul fondo in gara, quello proposto.
	Body string `json:"body"`
	// MoveTo: la fase proposta, la prossima in cui il processo chiede un'approvazione.
	MoveTo string `json:"move_to"`
}

// UseApprovals collega le campagne alle approvazioni: una decisione presa per tutte vale per ciascuna.
func (c *Campaigns) UseApprovals(ap *approval.Service) {
	c.approvals = ap
	ap.OnClose(approval.SubjectCampaign, c.approvalClosed)
	ap.DecidedElsewhere(gateDecided)
	c.eng.OnPhasesRenamed(func(ctx context.Context, tx pgx.Tx, typeKey string, phases map[string]string) error {
		if typeKey != TypeKey {
			return nil
		}
		for old, name := range phases {
			if err := campaignsql.New(tx).RenameApprovePhase(ctx, campaignsql.RenameApprovePhaseParams{OldName: old, NewName: name}); err != nil {
				return err
			}
		}
		return nil
	})
}

// decidesFreely: chi segue la finanza può scegliere chiunque, anche sé stesso. Chi gestisce solo la campagna la porta a un
// organo: scegliersi chi firma i soldi sarebbe come firmarli.
func decidesFreely(a engine.Actor) bool { return a.Has(rbac.FinanceWrite) || a.Has("tenant.admin") }

// ApprovalChoices dice chi può decidere la campagna e dove passeranno le richieste.
func (c *Campaigns) ApprovalChoices(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*ApprovalChoices, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	q := campaignsql.New(tx)
	out := &ApprovalChoices{Bodies: []DeciderChoice{}, Free: decidesFreely(actor)}
	if out.Body, err = q.FundBody(ctx, x.FundID); err != nil {
		return nil, err
	}
	bodies, err := q.DecidingBodies(ctx)
	if err != nil {
		return nil, err
	}
	for _, b := range bodies {
		if out.Free || out.Body == "" || b.ID == out.Body {
			out.Bodies = append(out.Bodies, DeciderChoice(b))
		}
	}
	out.MoveTo, err = c.nextApproval(ctx, tx, x)
	return out, err
}

// nextApproval è la fase verso cui vanno più richieste della campagna e in cui il processo chiede un'approvazione: vuota se
// nessuna la chiede.
func (c *Campaigns) nextApproval(ctx context.Context, tx pgx.Tx, x *Campaign) (string, error) {
	reqs, err := requestsOf(ctx, tx, x)
	if err != nil {
		return "", err
	}
	best, count := "", map[string]int{}
	for _, r := range reqs {
		if r.PaidBy != "" {
			continue
		}
		el, err := c.eng.Get(ctx, tx, engine.SystemReader, r.ID)
		if err != nil {
			return "", err
		}
		fl, err := c.eng.FlowOf(ctx, tx, el)
		if err != nil {
			return "", err
		}
		phase := approvalAhead(fl, el.State)
		if count[phase]++; phase != "" && count[phase] > count[best] {
			best = phase
		}
	}
	return best, nil
}

// AskApproval chiede una sola approvazione per tutte le richieste dentro una campagna già chiusa.
func (c *Campaigns) AskApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ApprovalInput) (*Campaign, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	switch {
	case x.Status != CampaignClosed:
		return nil, engine.InvalidCode("validation.campagna.not_closed", "status", "la campagna non è chiusa")
	case x.Approval.pending():
		return nil, engine.InvalidCode("validation.campagna.approval_pending", "status", "la campagna aspetta già una decisione")
	case x.Approval.approved():
		return nil, engine.InvalidCode("validation.campagna.approval_done", "status", "la campagna è già approvata")
	}
	if err := c.askApproval(ctx, tx, actor, x, in); err != nil {
		return nil, err
	}
	return c.Get(ctx, tx, actor, id)
}

func (c *Campaigns) askApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *Campaign, in ApprovalInput) error {
	won, err := c.won(ctx, tx, x.ID)
	if err != nil {
		return err
	}
	if len(won) == 0 {
		return engine.InvalidCode("validation.campagna.approval_empty", "decider", "nessuna richiesta è dentro: non c'è niente da approvare")
	}
	to, err := approvePhase(ctx, tx, in.MoveTo)
	if err != nil {
		return err
	}
	rule, err := c.decider(ctx, tx, actor, x, in)
	if err != nil {
		return err
	}
	var total int64
	for _, r := range won {
		total += r.AmountCents + r.LaterCents
	}
	payload := campaignApprovalAsked{Requests: len(won), TotalCents: total, Decider: in.Decider, MoveTo: to}
	if err := audited(ctx, tx, actor, "demand.campaign.ask_approval", x.ID, payload); err != nil {
		return err
	}
	q := campaignsql.New(tx)
	if rule == nil {
		if err := q.SetCampaignApproval(ctx, campaignsql.SetCampaignApprovalParams{ID: x.ID, ApproveTo: to}); err != nil {
			return err
		}
		return c.applyApproval(ctx, tx, actor, x.ID)
	}
	label := i18n.Tc(ctx, "demand.approval.label", i18n.P{"year": x.FiscalYear})
	reqID, err := c.approvals.OpenSubjectRule(ctx, tx, actor, &engine.Element{Title: x.Title}, approval.SubjectCampaign, label, total, *rule)
	if err != nil {
		return err
	}
	return q.SetCampaignApproval(ctx, campaignsql.SetCampaignApprovalParams{ID: x.ID, RequestID: &reqID, ApproveTo: to})
}

// decider traduce la scelta in una regola con un passo solo; nil se decide chi sta chiedendo.
func (c *Campaigns) decider(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *Campaign, in ApprovalInput) (*approval.Rule, error) {
	free := decidesFreely(actor)
	step := approval.Step{}
	switch in.Decider {
	case DeciderSelf:
		if !free {
			return nil, engine.InvalidCode("validation.campagna.decider_finance", "decider", "decide da sé solo chi segue la finanza: scegli un organo")
		}
		return nil, nil
	case DeciderBody:
		body, err := campaignsql.New(tx).FundBody(ctx, x.FundID)
		if err != nil {
			return nil, err
		}
		if !free && body != "" && body != in.ID {
			return nil, engine.InvalidCode("validation.campagna.decider_fund", "id", "sui soldi di questo fondo decide il suo organo")
		}
		step.Approvers = []approval.Approver{{Body: in.ID}}
	case DeciderGroup, DeciderMember:
		if !free {
			return nil, engine.InvalidCode("validation.campagna.decider_finance", "decider", "solo chi segue la finanza può scegliere un gruppo o una persona: scegli un organo")
		}
		if step.Mode, step.Approvers = approval.ModeAny, []approval.Approver{{Group: in.ID}}; in.Decider == DeciderMember {
			step.Approvers = []approval.Approver{{Member: in.ID}}
		}
	default:
		return nil, engine.InvalidValue("decider", "scegli chi decide")
	}
	if !uuidShaped(in.ID) {
		return nil, engine.InvalidCode("validation.required", "id", "scegli chi decide")
	}
	return &approval.Rule{Steps: []approval.Step{step}}, nil
}

// approvePhase controlla la fase in cui passano le richieste approvate: una delle loro, e non una che le chiude.
func approvePhase(ctx context.Context, tx pgx.Tx, name string) (string, error) {
	if name = strings.TrimSpace(name); name == "" {
		return "", nil
	}
	t, err := engine.LoadType(ctx, tx, TypeKey)
	if err != nil {
		return "", err
	}
	st, ok := t.State(name)
	if !ok || st.Category == "done" || st.Category == "cancelled" {
		return "", engine.InvalidValue("move_to", "scegli una fase in cui il lavoro va avanti")
	}
	return st.Name, nil
}

// approval completa una campagna chiusa con la sua approvazione unica, se è stata chiesta.
func (x *Campaign) approval(ctx context.Context, tx pgx.Tx, actor engine.Actor, ap *approval.Service) error {
	q := campaignsql.New(tx)
	st, err := q.CampaignApprovalState(ctx, x.ID)
	if err != nil || (st.ApprovedAt == nil && st.RequestID == "") {
		return err
	}
	x.Approval = &CampaignApproval{MoveTo: st.ApproveTo, ApprovedAt: st.ApprovedAt, ApprovedBy: st.ApprovedBy, Left: []Leftover{}}
	if st.RequestID != "" && ap != nil {
		if x.Approval.Request, err = ap.ForRequest(ctx, tx, actor, st.RequestID); err != nil {
			return err
		}
	}
	rows, err := q.ListLeftovers(ctx, x.ID)
	for _, r := range rows {
		l := Leftover{ElementID: r.ElementID, Key: r.Ref, Title: r.Title, Reason: r.Reason, Code: r.Code}
		if len(r.Params) > 0 {
			if err := json.Unmarshal(r.Params, &l.Params); err != nil {
				return err
			}
		}
		x.Approval.Left = append(x.Approval.Left, l)
	}
	return err
}

func (a *CampaignApproval) approved() bool { return a != nil && a.ApprovedAt != nil }

func (a *CampaignApproval) pending() bool {
	return a != nil && a.ApprovedAt == nil && a.Request != nil && a.Request.Status == "pending"
}

// ApprovalReview è ciò che legge chi decide una campagna: che cosa parte, quanto costa e quante restano fuori.
type ApprovalReview struct {
	CampaignID   string        `json:"campaign_id"`
	Campaign     string        `json:"campaign"`
	FiscalYear   string        `json:"fiscal_year"`
	Fund         string        `json:"fund"`
	MoveTo       string        `json:"move_to"`
	AmountCents  int64         `json:"amount_cents"`
	LaterCents   int64         `json:"later_cents"`
	BudgetCents  *int64        `json:"budget_cents"` // i soldi in gara
	Requests     []BaselineRow `json:"requests"`
	LeftOut      int           `json:"left_out"`
	LeftOutCents int64         `json:"left_out_cents"`
}

// ForApproval legge la campagna della richiesta di approvazione indicata. Chi chiama ha già controllato che si possa vedere.
func (c *Campaigns) ForApproval(ctx context.Context, tx pgx.Tx, requestID string) (*ApprovalReview, error) {
	q := campaignsql.New(tx)
	id, err := q.CampaignAsked(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	row, err := q.GetCampaign(ctx, id)
	if err != nil {
		return nil, err
	}
	st, err := q.CampaignApprovalState(ctx, id)
	if err != nil {
		return nil, err
	}
	b, err := q.ClosingBaseline(ctx, id)
	if err != nil {
		return nil, err
	}
	photo, err := c.baseline(ctx, tx, b, true)
	if err != nil {
		return nil, err
	}
	out := &ApprovalReview{CampaignID: id, Campaign: row.Title, FiscalYear: row.FiscalYear, Fund: row.Fund, MoveTo: st.ApproveTo,
		BudgetCents: photo.EnvelopeCents, Requests: []BaselineRow{}}
	for _, r := range photo.Rows {
		if !r.Inside {
			out.LeftOut++
			out.LeftOutCents += r.AskedCents
			continue
		}
		out.Requests = append(out.Requests, r)
		out.AmountCents += r.AmountCents
		out.LaterCents += r.LaterCents
	}
	return out, nil
}
