package projects

import (
	"regia/internal/modules/projects/change"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/numbers"
	"regia/internal/modules/projects/oversight"
	"regia/internal/modules/projects/part"
	"regia/internal/modules/projects/plan"
	"regia/internal/modules/projects/program"
	"regia/internal/modules/projects/supplier"
)

// Tipi del pacchetto core che il resto di Regia usa attraverso il modulo.
type (
	Budget        = core.Budget
	BudgetRef     = core.BudgetRef
	DraftStep     = core.DraftStep
	Head          = core.Head
	ItemRef       = core.ItemRef
	MissingDoc    = core.MissingDoc
	MoneyAsk      = core.MoneyAsk
	MoneyBlock    = core.MoneyBlock
	Phase         = core.Phase
	Plan          = core.Plan
	Ref           = core.Ref
	RoleRef       = core.RoleRef
	ScenarioInput = core.ScenarioInput
	ScenarioLine  = core.ScenarioLine
	Settings      = core.Settings
	SettingsInput = core.SettingsInput
)

// Costanti del pacchetto core che il resto di Regia usa attraverso il modulo.
const (
	CRPolicyStage       = core.CRPolicyStage
	GatePolicyStage     = core.GatePolicyStage
	ModeWaterfall       = core.ModeWaterfall
	PermPlan            = core.PermPlan
	RequestType         = core.RequestType
	RoleAreaPM          = core.RoleAreaPM
	RoleProgramManager  = core.RoleProgramManager
	RoleSupplierContact = core.RoleSupplierContact
	SpaceKey            = core.SpaceKey
	TypeChangeRequest   = core.TypeChangeRequest
	TypeDeliverable     = core.TypeDeliverable
	TypeMilestone       = core.TypeMilestone
	TypeProgram         = core.TypeProgram
	TypeProgressClaim   = core.TypeProgressClaim
	TypeProject         = core.TypeProject
	TypeWorkPackage     = core.TypeWorkPackage
)

// Funzioni del pacchetto core che il resto di Regia usa attraverso il modulo.
var (
	BriefHistory              = core.BriefHistory
	BriefsMatching            = core.BriefsMatching
	LatestBrief               = core.LatestBrief
	LiveProjectTitles         = core.LiveProjectTitles
	LockBriefImport           = core.LockBriefImport
	ManagerRole               = core.ManagerRole
	ProjectHasRequirementText = core.ProjectHasRequirementText
	ProjectHasWorkPackageFor  = core.ProjectHasWorkPackageFor
	ProjectIDsOfRequest       = core.ProjectIDsOfRequest
	ProjectsOfOrigin          = core.ProjectsOfOrigin
	SaveBrief                 = core.SaveBrief
)

// Tipi del pacchetto gates che il resto di Regia usa attraverso il modulo.
type (
	HeldParts     = gates.HeldParts
	OpenCondition = gates.OpenCondition
)

// Tipi del pacchetto plan che il resto di Regia usa attraverso il modulo.
type (
	Baseline      = plan.Baseline
	DepInput      = plan.DepInput
	ItemInput     = plan.ItemInput
	ItemPatch     = plan.ItemPatch
	ItemView      = plan.ItemView
	PartMoney     = plan.PartMoney
	Parts         = plan.Parts
	PhaseInput    = plan.PhaseInput
	PlanTemplate  = plan.PlanTemplate
	ProgressInput = plan.ProgressInput
	ProjectInput  = plan.ProjectInput
	RequestRoles  = plan.RequestRoles
	TemplatePhase = plan.TemplatePhase
)

// Costanti del pacchetto plan che il resto di Regia usa attraverso il modulo.
const (
	FactPartsToAccept = plan.FactPartsToAccept
)

// Funzioni del pacchetto plan che il resto di Regia usa attraverso il modulo.
var (
	CheckTransferScope = plan.CheckTransferScope
)

// Tipi del pacchetto numbers che il resto di Regia usa attraverso il modulo.
type (
	ListQuery         = numbers.ListQuery
	Numbers           = numbers.Numbers
	RequestProjectRef = numbers.RequestProjectRef
	RequestProjects   = numbers.RequestProjects
	Summary           = numbers.Summary
	TrancheInput      = numbers.TrancheInput
	Tranches          = numbers.Tranches
)

// Funzioni del pacchetto numbers che il resto di Regia usa attraverso il modulo.
var (
	EnsureTranches      = numbers.EnsureTranches
	PlannedPct          = numbers.PlannedPct
	QualityThreshold    = numbers.QualityThreshold
	SetQualityThreshold = numbers.SetQualityThreshold
)

// Tipi del pacchetto supplier che il resto di Regia usa attraverso il modulo.
type (
	ClaimInput       = supplier.ClaimInput
	DeliverableInput = supplier.DeliverableInput
	InviteCheck      = supplier.InviteCheck
	SupplierInput    = supplier.SupplierInput
	SupplierView     = supplier.SupplierView
	Waiting          = supplier.Waiting
)

// Funzioni del pacchetto supplier che il resto di Regia usa attraverso il modulo.
var (
	WaitingFor = supplier.WaitingFor
)

// Tipi del pacchetto part che il resto di Regia usa attraverso il modulo.
type (
	AppProjects     = part.AppProjects
	DeliverableEdit = part.DeliverableEdit
	Incoming        = part.Incoming
	IncomingInput   = part.IncomingInput
	MyParts         = part.MyParts
	PartBoard       = part.PartBoard
)

// Tipi del pacchetto change che il resto di Regia usa attraverso il modulo.
type (
	ChangeRequest      = change.ChangeRequest
	ChangeRequestInput = change.ChangeRequestInput
	ProjectTrace       = change.ProjectTrace
	RetroRequest       = change.RetroRequest
	RetroRequestFunc   = change.RetroRequestFunc
	ToleranceInput     = change.ToleranceInput
	TraceLink          = change.TraceLink
)

// Costanti del pacchetto change che il resto di Regia usa attraverso il modulo.
const (
	ActionCreateProject       = change.ActionCreateProject
	ActionRegisterInPortfolio = change.ActionRegisterInPortfolio
	FactCancelledProjects     = change.FactCancelledProjects
	FactOpenProjects          = change.FactOpenProjects
	FactStartedProjects       = change.FactStartedProjects
)

// Tipi del pacchetto program che il resto di Regia usa attraverso il modulo.
type (
	CrossDepInput    = program.CrossDepInput
	Portfolio        = program.Portfolio
	PortfolioProject = program.PortfolioProject
	ProgramInput     = program.ProgramInput
	ProgramView      = program.ProgramView
)

// Tipi del pacchetto oversight che il resto di Regia usa attraverso il modulo.
type (
	FollowedPath   = oversight.Path
	Oversight      = oversight.Overview
	OversightTimes = oversight.Times
)
