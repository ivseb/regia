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

type campaignProposal struct {
	ElementID   string `json:"element_id"`
	AmountCents int64  `json:"amount_cents"`
	LaterCents  int64  `json:"later_cents"`
}

type campaignAuditPayload interface {
	campaignCreated | campaignChanges | campaignOpened | campaignInvite | campaignDeadline |
		campaignRemoval | campaignRequestsAdded | campaignRequestRemoved | campaignWorkshop |
		campaignBaseline | campaignClosed | campaignReopened | campaignProposal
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
