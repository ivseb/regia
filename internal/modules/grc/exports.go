package grc

import (
	"regia/internal/modules/grc/audit"
	"regia/internal/modules/grc/catalog"
	"regia/internal/modules/grc/controls"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/coverage"
	"regia/internal/modules/grc/evidence"
)

// Tipi del pacchetto core che il resto di Regia usa attraverso il modulo.
type (
	Settings = core.Settings
)

// Costanti del pacchetto core che il resto di Regia usa attraverso il modulo.
const (
	AppType               = core.AppType
	CollectorVerification = core.CollectorVerification
	ControlType           = core.ControlType
	EvidenceType          = core.EvidenceType
	PackageFormat         = core.PackageFormat
	PermAdmin             = core.PermAdmin
)

// Funzioni del pacchetto core che il resto di Regia usa attraverso il modulo.
var (
	ControlDecisions     = core.ControlDecisions
	ControlTitle         = core.ControlTitle
	RequirementDecisions = core.RequirementDecisions
	RequirementLabel     = core.RequirementLabel
	ScopeName            = core.ScopeName
)

// Tipi del pacchetto catalog che il resto di Regia usa attraverso il modulo.
type (
	CatalogFile     = catalog.CatalogFile
	CatalogItem     = catalog.CatalogItem
	FrameworkDetail = catalog.FrameworkDetail
	FrameworkInfo   = catalog.FrameworkInfo
	FrameworkMeta   = catalog.FrameworkMeta
	ImportOptions   = catalog.ImportOptions
	Library         = catalog.Library
	LinksView       = catalog.LinksView
	MappingInput    = catalog.MappingInput
	MappingView     = catalog.MappingView
	RecomputeResult = catalog.RecomputeResult
	VersionMeta     = catalog.VersionMeta
)

// Variabili del pacchetto catalog che il resto di Regia usa attraverso il modulo.
var (
	RelationNames = catalog.RelationNames
)

// Funzioni del pacchetto catalog che il resto di Regia usa attraverso il modulo.
var (
	CatalogFromCSV   = catalog.CatalogFromCSV
	DecodeCatalog    = catalog.DecodeCatalog
	FromOSCAL        = catalog.FromOSCAL
	MappingsFromCSV  = catalog.MappingsFromCSV
	ToOSCAL          = catalog.ToOSCAL
	WriteCatalogCSV  = catalog.WriteCatalogCSV
	WriteMappingsCSV = catalog.WriteMappingsCSV
)

// Tipi del pacchetto coverage che il resto di Regia usa attraverso il modulo.
type (
	Dashboard         = coverage.Dashboard
	Decision          = coverage.Decision
	EvidenceRef       = coverage.EvidenceRef
	FrameworkCoverage = coverage.FrameworkCoverage
	RequirementDetail = coverage.RequirementDetail
	RuleInput         = coverage.RuleInput
	RulesView         = coverage.RulesView
	ScopeCompliance   = coverage.ScopeCompliance
)

// Tipi del pacchetto evidence che il resto di Regia usa attraverso il modulo.
type (
	AutoEvidence   = evidence.AutoEvidence
	AutoResult     = evidence.AutoResult
	EvidenceInput  = evidence.EvidenceInput
	EvidenceUpdate = evidence.EvidenceUpdate
	EvidenceView   = evidence.EvidenceView
	LinkInput      = evidence.LinkInput
	LinkResult     = evidence.LinkResult
	LinkedControl  = evidence.LinkedControl
	ValidateInput  = evidence.ValidateInput
)

// Variabili del pacchetto evidence che il resto di Regia usa attraverso il modulo.
var (
	KindNamesEvidence = evidence.KindNamesEvidence
)

// Tipi del pacchetto controls che il resto di Regia usa attraverso il modulo.
type (
	BulkMapInput     = controls.BulkMapInput
	ControlInput     = controls.ControlInput
	ControlUpdate    = controls.ControlUpdate
	ControlView      = controls.ControlView
	DecideInput      = controls.DecideInput
	EffRuleInput     = controls.EffRuleInput
	MappedInput      = controls.MappedInput
	Proposal         = controls.Proposal
	RiskControlsView = controls.RiskControlsView
	SyncResult       = controls.SyncResult
	Workbench        = controls.Workbench
)

// Tipi del pacchetto audit che il resto di Regia usa attraverso il modulo.
type (
	AnswerInput      = audit.AnswerInput
	AuditHome        = audit.AuditHome
	CommentInput     = audit.CommentInput
	ControlAudit     = audit.ControlAudit
	DrawInput        = audit.DrawInput
	EngagementDetail = audit.EngagementDetail
	EngagementInput  = audit.EngagementInput
	EngagementUpdate = audit.EngagementUpdate
	FileSource       = audit.FileSource
	Finding          = audit.Finding
	FindingInput     = audit.FindingInput
	FindingUpdate    = audit.FindingUpdate
	PlanInput        = audit.PlanInput
	Request          = audit.Request
	RequestInput     = audit.RequestInput
	RequestUpdate    = audit.RequestUpdate
	Sample           = audit.Sample
)
