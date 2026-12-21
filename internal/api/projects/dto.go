package projects

import (
	"time"

	"regia/internal/engine"
	"regia/internal/modules/planning"
	"regia/internal/modules/projects"
)

type scenarioInput struct {
	Scenario projects.ScenarioInput `json:"scenario"`
	Confirm  string                 `json:"confirm"`
}

type suggestionInput struct {
	Goal     string                 `json:"goal"`
	Scenario projects.ScenarioInput `json:"scenario"`
	Consent  bool                   `json:"consent"`
}

type autoPlanInput struct {
	Replan bool   `json:"replan"`
	From   string `json:"from"`
}

type scheduleInput struct {
	Start   string `json:"start"`
	End     string `json:"end"`
	Cascade *bool  `json:"cascade"`
}

type dependenciesInput struct {
	Deps []projects.DepInput `json:"depends_on"`
}

type attachInput struct {
	Request string `json:"request"`
}

type noteInput struct {
	Note string `json:"note"`
}

type submitInput struct {
	Reason string `json:"reason"`
}

type programInput struct {
	Program string `json:"program"`
}

type inviteInput struct {
	Email string `json:"email"`
	Name  string `json:"display_name"`
}

type deadlineInput struct {
	Deadline string `json:"deadline"`
}

type spaceInput struct {
	Space string `json:"space"`
}

type epicInput struct {
	Epic string `json:"epic"`
}

type itemsOut[T any] struct {
	Items []T `json:"items"`
}

type projectPage struct {
	Items []projects.Summary `json:"items"`
	More  bool               `json:"more"`
}

type overviewOut struct {
	Numbers      *projects.Numbers `json:"numbers"`
	Project      projects.Head     `json:"project"`
	Phases       []projects.Phase  `json:"phases"`
	CanEdit      bool              `json:"can_edit"`
	CanLinkRisks bool              `json:"can_link_risks"`
}

type scheduleOut struct {
	Changes []planning.Change `json:"changes"`
}

type requestProjectOut struct {
	Project   *projects.Ref `json:"project"`
	Approved  bool          `json:"approved"`
	Cancelled bool          `json:"cancelled"`
}

type createdOut struct {
	Project *engine.Element `json:"project"`
	Created bool            `json:"created"`
}

type programOut struct {
	Program *projects.Ref `json:"program"`
}

type invitationOut struct {
	Supplier *projects.SupplierView `json:"supplier"`
	Invited  bool                   `json:"invited"`
	Emailed  bool                   `json:"emailed"`
}

type briefEntry struct {
	Revision int          `json:"revision"`
	When     time.Time    `json:"when"`
	Who      string       `json:"who"`
	Document ProjectBrief `json:"document"`
}

type briefHistoryOut struct {
	Items []briefEntry `json:"items"`
	Edit  bool         `json:"edit"`
}

type briefEvent struct {
	Revision int    `json:"revision"`
	Kind     string `json:"kind"`
}

// I campi di suggestedItem e planContext stanno in ordine alfabetico di chiave JSON: il testo va al
// modello, e l'ordine delle chiavi deve restare quello di una mappa serializzata.
type suggestedItem struct {
	End      *string `json:"end"`
	Item     string  `json:"item"`
	Kind     string  `json:"kind"`
	Progress float64 `json:"progress"`
	Start    *string `json:"start"`
}

type planContext struct {
	Capacity           *float64                 `json:"capacity_days_per_week,omitempty"`
	Days               *int                     `json:"days,omitempty"`
	Due                *string                  `json:"due"`
	Effects            *[]projects.ScenarioLine `json:"effects,omitempty"`
	FirstAvailableDate *string                  `json:"first_available_date,omitempty"`
	Goal               string                   `json:"goal"`
	Items              []suggestedItem          `json:"items"`
	Mode               string                   `json:"mode"`
	Phase              string                   `json:"phase,omitempty"`
	Project            string                   `json:"project"`
	Requirements       *[]string                `json:"requirements,omitempty"`
	Scope              string                   `json:"scope"`
	Summary            string                   `json:"summary"`
	Version            *int                     `json:"version,omitempty"`
}

func itemList[T any](items []T) itemsOut[T] { return itemsOut[T]{Items: items} }
