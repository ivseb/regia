package demand

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

type campaignCreated struct {
	Title      string `json:"title"`
	FiscalYear string `json:"fiscal_year"`
}

// Un campo di raggruppamento svuotato deve comparire nel registro anche se vale "".
type campaignChanges struct {
	Title         *string `json:"title,omitempty"`
	GroupField    *string `json:"group_field,omitempty"`
	SubgroupField *string `json:"subgroup_field,omitempty"`
	Note          bool    `json:"note,omitempty"`
	Phases        *int    `json:"phases,omitempty"`
	Rules         *Rules  `json:"rules,omitempty"`
}

type campaignOpened struct {
	Invited int `json:"invited"`
}

type campaignInvite struct {
	MemberID string  `json:"member_id"`
	Group    *string `json:"group,omitempty"`
}

type campaignDeadline struct {
	Phase    string  `json:"phase"`
	DueOn    string  `json:"due_on"`
	Group    *string `json:"group,omitempty"`
	Subgroup *string `json:"subgroup,omitempty"`
}

type campaignRemoval struct {
	Removed string `json:"removed"`
}

type campaignRequestsAdded struct {
	RequestsAdded int `json:"requests_added"`
}

type campaignRequestRemoved struct {
	RequestRemoved string `json:"request_removed"`
}

type campaignWorkshop struct {
	WorkshopMeeting string `json:"workshop_meeting"`
	Requests        int    `json:"requests"`
}

type campaignBaseline struct {
	BaselineID string `json:"baseline_id"`
	Requests   int    `json:"requests"`
	TotalCents int64  `json:"total_cents"`
}

func (b *Baseline) auditData() campaignBaseline {
	return campaignBaseline{BaselineID: b.ID, Requests: b.Items, TotalCents: b.TotalCents}
}

type campaignClosed struct {
	campaignBaseline
	Inside  int  `json:"inside"`
	Moved   int  `json:"moved"`
	Skipped int  `json:"skipped"`
	Early   bool `json:"early,omitempty"`
}

type campaignReopened struct {
	Reason string `json:"reason"`
}

type campaignApprovalAsked struct {
	Requests   int    `json:"requests"`
	TotalCents int64  `json:"total_cents"`
	Decider    string `json:"decider"`
	MoveTo     string `json:"move_to,omitempty"`
}

type campaignApproved struct {
	Started int `json:"started"`
	Left    int `json:"left"`
}

type campaignProposal struct {
	ElementID   string `json:"element_id"`
	AmountCents int64  `json:"amount_cents"`
	LaterCents  int64  `json:"later_cents"`
}

type campaignAuditPayload interface {
	campaignCreated | campaignChanges | campaignOpened | campaignInvite | campaignDeadline |
		campaignRemoval | campaignRequestsAdded | campaignRequestRemoved | campaignWorkshop |
		campaignBaseline | campaignClosed | campaignReopened | campaignProposal |
		campaignApprovalAsked | campaignApproved
}

func audited[P campaignAuditPayload](ctx context.Context, tx pgx.Tx, a engine.Actor, action, id string, payload P) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "demand_campaign", EntityID: id,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}, payload)
}

type campaignNotification struct {
	Event      string  `json:"event"`
	CampaignID string  `json:"campaign_id"`
	Campaign   string  `json:"campaign"`
	Year       string  `json:"year"`
	Phase      *string `json:"phase,omitempty"`
	Until      *string `json:"until,omitempty"`
	Group      *string `json:"group,omitempty"`
	*campaignReminder
}

type campaignReminder struct {
	Due        string `json:"due"`
	DaysLeft   int    `json:"days_left"`
	Incomplete int    `json:"incomplete"`
}

func (x *Campaign) notification(event string) campaignNotification {
	p := campaignNotification{Event: event, CampaignID: x.ID, Campaign: x.Title, Year: x.FiscalYear}
	if phase := x.CurrentPhase; phase != nil {
		p.Phase, p.Until = &phase.Label, phase.EndsOn
	}
	return p
}

func (x *Campaign) reminder(d Deadline, daysLeft int) campaignNotification {
	p := x.notification("campaign_reminder")
	// La scadenza può riferirsi a una fase diversa da quella in corso.
	p.Phase = &d.PhaseLabel
	p.Group = sqlval.OptionalString(d.GroupLabel)
	p.campaignReminder = &campaignReminder{Due: d.DueOn, DaysLeft: daysLeft, Incomplete: d.Incomplete}
	return p
}

func (p campaignNotification) send(ctx context.Context, tx pgx.Tx, members []string) error {
	_, err := notify.EmitDirectPayload(ctx, tx, notify.KindProject, members, p)
	return err
}

// campaignOutcome è ciò che la campagna ha deciso per una richiesta; Note è che cosa resta fuori, o perché non ora.
type campaignOutcome struct {
	Event       string `json:"event"`
	CampaignID  string `json:"campaign_id"`
	Campaign    string `json:"campaign"`
	AmountCents int64  `json:"amount_cents,omitempty"`
	LaterCents  int64  `json:"later_cents,omitempty"`
	AskedCents  int64  `json:"asked_cents"`
	Note        string `json:"note,omitempty"`
	// Waits: la campagna è chiusa ma chi decide sui soldi deve ancora approvarla.
	Waits bool `json:"waits,omitempty"`
}

func (x *Campaign) outcome(it CensusItem) campaignOutcome {
	p := campaignOutcome{Event: notify.CampaignLeftOut, CampaignID: x.ID, Campaign: x.Title, AskedCents: it.AskedCents}
	if it.Inside {
		p.Event, p.AmountCents, p.LaterCents = notify.CampaignWon, it.AmountCents, it.LaterCents
	}
	if it.Inside || it.NotNow {
		p.Note = it.Note
	}
	return p
}
