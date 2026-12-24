package devsecops

import (
	"regia/internal/modules/devsecops/connect"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/gate"
	"regia/internal/modules/devsecops/hosting"
	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/ops"
	"regia/internal/modules/devsecops/pipeline"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/posture"
	"regia/internal/modules/devsecops/release"
	"regia/internal/modules/devsecops/remedy"
	"regia/internal/modules/devsecops/vulns"
)

// ResultsChoice è un progetto dei fogli di risultati da importare.
type ResultsChoice = pipeline.ResultsChoice

// Tipi del pacchetto core che il resto di Regia usa attraverso il modulo.
type (
	HistoryPage = core.HistoryPage
	Settings    = core.Settings
)

// Costanti del pacchetto core che il resto di Regia usa attraverso il modulo.
const (
	PermRead = core.PermRead
)

// Funzioni del pacchetto core che il resto di Regia usa attraverso il modulo.
var (
	CanConfigure   = core.CanConfigure
	VisibleHistory = core.VisibleHistory
)

// Tipi del pacchetto vulns che il resto di Regia usa attraverso il modulo.
type (
	BulkInput            = vulns.BulkInput
	CVEReceipt           = vulns.CVEReceipt
	ExceptionInput       = vulns.ExceptionInput
	ExceptionView        = vulns.ExceptionView
	HandoffInput         = vulns.HandoffInput
	ManualFindingInput   = vulns.ManualFindingInput
	ManualFindingUpdate  = vulns.ManualFindingUpdate
	PolicyPreview        = vulns.PolicyPreview
	Receipt              = vulns.Receipt
	ReleaseSettingsInput = vulns.ReleaseSettingsInput
	RenewInput           = vulns.RenewInput
	StatementInput       = vulns.StatementInput
	StepDoneInput        = vulns.StepDoneInput
	VulnFilter           = vulns.VulnFilter
	VulnGroup            = vulns.VulnGroup
	VulnGrouping         = vulns.VulnGrouping
	VulnItem             = vulns.VulnItem
	VulnList             = vulns.VulnList
	VulnPolicy           = vulns.VulnPolicy
)

// Costanti del pacchetto vulns che il resto di Regia usa attraverso il modulo.
const (
	PolicyVulnException = vulns.PolicyVulnException
)

// Variabili del pacchetto vulns che il resto di Regia usa attraverso il modulo.
var (
	VulnCriticalities = vulns.VulnCriticalities
	VulnSeverities    = vulns.VulnSeverities
)

// Funzioni del pacchetto vulns che il resto di Regia usa attraverso il modulo.
var (
	AnalysisRevision       = vulns.AnalysisRevision
	CVEGapHistory          = vulns.CVEGapHistory
	CVEGapSources          = vulns.CVEGapSources
	CVEProfileFeatures     = vulns.CVEProfileFeatures
	CanAct                 = vulns.CanAct
	CanSecure              = vulns.CanSecure
	ClearCVEProfile        = vulns.ClearCVEProfile
	CloseCVEGap            = vulns.CloseCVEGap
	DefaultVulnPolicy      = vulns.DefaultVulnPolicy
	Follows                = vulns.Follows
	LoadCVEGap             = vulns.LoadCVEGap
	LoadCVEProfileSummary  = vulns.LoadCVEProfileSummary
	OpenCVEGaps            = vulns.OpenCVEGaps
	OpenVulnerabilityStats = vulns.OpenVulnerabilityStats
	OpenVulnerabilitiesOf  = vulns.OpenVulnerabilitiesOf
	ParseScannerReport     = vulns.ParseScannerReport
	RecordCVEReceipt       = vulns.RecordCVEReceipt
	SetCVEProfile          = vulns.SetCVEProfile
)

// Tipi del pacchetto plan che il resto di Regia usa attraverso il modulo.
type (
	Blackout      = plan.Blackout
	BlackoutInput = plan.BlackoutInput
	ChangeAuth    = plan.ChangeAuth
	ItemInput     = plan.ItemInput
	PlanInput     = plan.PlanInput
	ReleaseFilter = plan.ReleaseFilter
	WindowSpec    = plan.WindowSpec
)

// Costanti del pacchetto plan che il resto di Regia usa attraverso il modulo.
const (
	ChangeViaCAB            = plan.ChangeViaCAB
	ChangeViaExternal       = plan.ChangeViaExternal
	ChangeViaOwner          = plan.ChangeViaOwner
	ChangeViaRestrictedCAB  = plan.ChangeViaRestrictedCAB
	ChangeViaStandard       = plan.ChangeViaStandard
	EventChange             = plan.EventChange
	EventChangeInProduction = plan.EventChangeInProduction
	EventChangePlanned      = plan.EventChangePlanned
	FieldChangeClass        = plan.FieldChangeClass
	FieldChangeEnd          = plan.FieldChangeEnd
	FieldChangeModel        = plan.FieldChangeModel
	FieldChangeStart        = plan.FieldChangeStart
)

// Funzioni del pacchetto plan che il resto di Regia usa attraverso il modulo.
var (
	CanLinkChangeRequest         = plan.CanLinkChangeRequest
	CanManageReleases            = plan.CanManageReleases
	ChangeAuthorization          = plan.ChangeAuthorization
	ChangeAuthorizationByElement = plan.ChangeAuthorizationByElement
	ClearChangeAuthorized        = plan.ClearChangeAuthorized
	DeleteBlackout               = plan.DeleteBlackout
	ListBlackouts                = plan.ListBlackouts
	PlannedByOf                  = plan.PlannedByOf
	SaveBlackout                 = plan.SaveBlackout
	SetChangeAuthorized          = plan.SetChangeAuthorized
	SetModelWindow               = plan.SetModelWindow
)

// Tipi del pacchetto deploy che il resto di Regia usa attraverso il modulo.
type (
	BranchSettings   = deploy.BranchSettings
	ChangeInput      = deploy.ChangeInput
	EnvInput         = deploy.EnvInput
	JoinInput        = deploy.JoinInput
	ServiceInput     = deploy.ServiceInput
	ServiceInventory = deploy.ServiceInventory
)

// Funzioni del pacchetto deploy che il resto di Regia usa attraverso il modulo.
var (
	ServiceUnit = deploy.ServiceUnit
)

// Tipi del pacchetto ops che il resto di Regia usa attraverso il modulo.
type (
	Ops             = ops.Ops
	OpsActionInput  = ops.OpsActionInput
	OpsCall         = ops.OpsCall
	OpsEngine       = ops.OpsEngine
	OpsFilter       = ops.OpsFilter
	OpsRequestInput = ops.OpsRequestInput
	OpsRun          = ops.OpsRun
	OpsScope        = ops.OpsScope
	OpsSettings     = ops.OpsSettings
	OpsStatusInput  = ops.OpsStatusInput
	SimulatedEngine = ops.SimulatedEngine
	TxRunner        = ops.TxRunner
)

// Variabili del pacchetto ops che il resto di Regia usa attraverso il modulo.
var (
	ErrOpsFileMissing = ops.ErrOpsFileMissing
)

// Tipi del pacchetto pipeline che il resto di Regia usa attraverso il modulo.
type (
	AppPolicy       = pipeline.AppPolicy
	ChecklistItem   = pipeline.ChecklistItem
	ElementCommit   = pipeline.ElementCommit
	ElementCommits  = pipeline.ElementCommits
	PipelineView    = pipeline.PipelineView
	PolicyControl   = pipeline.PolicyControl
	PolicyDef       = pipeline.PolicyDef
	PolicyInput     = pipeline.PolicyInput
	ValidationError = pipeline.ValidationError
	VulnReport      = pipeline.VulnReport
)

// Costanti del pacchetto pipeline che il resto di Regia usa attraverso il modulo.
const (
	StOff     = pipeline.StOff
	StPartial = pipeline.StPartial
)

// Funzioni del pacchetto pipeline che il resto di Regia usa attraverso il modulo.
var (
	CheckPipeline        = pipeline.CheckPipeline
	PolicyFor            = pipeline.PolicyFor
	RecentPipelineChecks = pipeline.RecentPipelineChecks
)

// Tipi del pacchetto devboard che il resto di Regia usa attraverso il modulo.
type (
	DepPackage         = devboard.DepPackage
	InstallationFilter = devboard.InstallationFilter
	InstallationInput  = devboard.InstallationInput
	MatrixFilter       = devboard.MatrixFilter
	NewInstallation    = devboard.NewInstallation
)

// Tipi del pacchetto metrics che il resto di Regia usa attraverso il modulo.
type (
	DoraSettings     = metrics.DoraSettings
	FixPolicy        = metrics.FixPolicy
	ProductionDeploy = metrics.ProductionDeploy
)

// Costanti del pacchetto metrics che il resto di Regia usa attraverso il modulo.
const (
	PeriodMonth = metrics.PeriodMonth
	ScopeTenant = metrics.ScopeTenant
)

// Tipi del pacchetto gate che il resto di Regia usa attraverso il modulo.
type (
	DecisionFilter    = gate.DecisionFilter
	DiscoverySettings = gate.DiscoverySettings
	EvidenceMapItem   = gate.EvidenceMapItem
	GateApprover      = gate.GateApprover
	GateInput         = gate.GateInput
	GateOutcome       = gate.GateOutcome
	GatePage          = gate.GatePage
	GatePolicy        = gate.GatePolicy
	GateRule          = gate.GateRule
	ReleaseGateItem   = gate.ReleaseGateItem
)

// Costanti del pacchetto gate che il resto di Regia usa attraverso il modulo.
const (
	RuleAcceptance      = gate.RuleAcceptance
	RuleChangeApproved  = gate.RuleChangeApproved
	RuleRequirements    = gate.RuleRequirements
	RuleSectest         = gate.RuleSectest
	RuleVulnerabilities = gate.RuleVulnerabilities
	RuleWindow          = gate.RuleWindow
)

// Variabili del pacchetto gate che il resto di Regia usa attraverso il modulo.
var (
	GateLinkTabs = gate.GateLinkTabs
)

// Funzioni del pacchetto gate che il resto di Regia usa attraverso il modulo.
var (
	GateEnvironments      = gate.GateEnvironments
	ReadDiscoverySettings = gate.ReadDiscoverySettings
)

// Tipi del pacchetto release che il resto di Regia usa attraverso il modulo.
type (
	AppChanges         = release.AppChanges
	ArtifactInput      = release.ArtifactInput
	ArtifactKey        = release.ArtifactKey
	ArtifactWaiver     = release.ArtifactWaiver
	AssetReleaseInput  = release.AssetReleaseInput
	AssetReleaseItem   = release.AssetReleaseItem
	CABRelease         = release.CABRelease
	CABTask            = release.CABTask
	Calendar           = release.Calendar
	CalendarConflict   = release.CalendarConflict
	ChangeFile         = release.ChangeFile
	DeclareInput       = release.DeclareInput
	PlanUpdate         = release.PlanUpdate
	Production         = release.Production
	ProductionItem     = release.ProductionItem
	Ref                = release.Ref
	ReleaseChangeInput = release.ReleaseChangeInput
	ScopeInput         = release.ScopeInput
	ServiceChanges     = release.ServiceChanges
)

// Costanti del pacchetto release che il resto di Regia usa attraverso il modulo.
const (
	ChangesRelease = release.ChangesRelease
)

// Funzioni del pacchetto release che il resto di Regia usa attraverso il modulo.
var (
	CABTasks        = release.CABTasks
	HandoffTickets  = release.HandoffTickets
	InsertCABReview = release.InsertCABReview
	IsCABBody       = release.IsCABBody
	IsCABMeeting    = release.IsCABMeeting
	IsChangeSubject = release.IsChangeSubject
	LastCABReview   = release.LastCABReview
	LoadChangeFile  = release.LoadChangeFile
)

// Tipi del pacchetto remedy che il resto di Regia usa attraverso il modulo.
type (
	CampaignFilter         = remedy.CampaignFilter
	CampaignInput          = remedy.CampaignInput
	CampaignPatch          = remedy.CampaignPatch
	Decision               = remedy.Decision
	DependencyUpdateInput  = remedy.DependencyUpdateInput
	DependencyUpdatesInput = remedy.DependencyUpdatesInput
	FixFilter              = remedy.FixFilter
	InterventionFilter     = remedy.InterventionFilter
	PrepareFilter          = remedy.PrepareFilter
	PrepareView            = remedy.PrepareView
	RecipeInput            = remedy.RecipeInput
	RenovatePolicy         = remedy.RenovatePolicy
	RenovateServiceView    = remedy.RenovateServiceView
	UnownedVulns           = remedy.UnownedVulns
)

// Costanti del pacchetto remedy che il resto di Regia usa attraverso il modulo.
const (
	RenovatePath = remedy.RenovatePath
)

// Funzioni del pacchetto remedy che il resto di Regia usa attraverso il modulo.
var (
	RecipeStrategies = remedy.RecipeStrategies
)

// Tipi del pacchetto posture che il resto di Regia usa attraverso il modulo.
type (
	PostureFilter      = posture.Filter
	SecurityAskInput   = posture.AskInput
	ActionStepInput    = posture.StepInput
	SetAsideInput      = posture.SetAsideInput
	ReachApp           = posture.ReachApp
	Fleet              = posture.Fleet
	FleetApp           = posture.FleetApp
	WaiverAnswerInput  = posture.DecideInput
	WaiverAnswerResult = posture.DecideResult
	// MonthlySubscription dice se il report della sicurezza arriva ogni mese, e con quali filtri.
	MonthlySubscription = posture.Subscription
)

// Tipi del pacchetto hosting che il resto di Regia usa attraverso il modulo.
type (
	PlatformInput   = hosting.PlatformInput
	ProtectionInput = hosting.ProtectionInput
	VerifyInput     = hosting.VerifyInput
	BlockInput      = hosting.BlockInput
	DescribeInput   = hosting.DescribeInput
	SettleInput     = hosting.SettleInput
	MergeInput      = hosting.MergeInput
	SheetInput      = hosting.SheetInput
)

// PipelineKeyInput è l'unico tipo del pacchetto connect che il resto di Regia usa attraverso il modulo.
type PipelineKeyInput = connect.KeyInput
