package risk

import (
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/notices"
	"regia/internal/modules/risk/overview"
	"regia/internal/modules/risk/providers"
	"regia/internal/modules/risk/risks"
)

// Tipi del pacchetto core che il resto di Regia usa attraverso il modulo.
type (
	Norme = core.Norme
	Ref   = core.Ref
)

// Costanti del pacchetto core che il resto di Regia usa attraverso il modulo.
const (
	IncidentType     = core.IncidentType
	PermAdmin        = core.PermAdmin
	PermIncident     = core.PermIncident
	PolicyAcceptance = core.PolicyAcceptance
	RiskType         = core.RiskType
	RoleRiskOwner    = core.RoleRiskOwner
)

// Funzioni del pacchetto core che il resto di Regia usa attraverso il modulo.
var (
	DoraChosen          = core.DoraChosen
	HasOwnRegisterItems = core.HasOwnRegisterItems
	MatrixName          = core.MatrixName
	SetDoraApplies      = core.SetDoraApplies
)

// Tipi del pacchetto providers che il resto di Regia usa attraverso il modulo.
type (
	AppProviders  = providers.AppProviders
	Contract      = providers.Contract
	ContractInput = providers.ContractInput
	Entity        = providers.Entity
	EntityInput   = providers.EntityInput
	ProviderInput = providers.ProviderInput
	ProviderView  = providers.ProviderView
	Settings      = providers.Settings
)

// Variabili del pacchetto providers che il resto di Regia usa attraverso il modulo.
var (
	EntityTypes = providers.EntityTypes
)

// Tipi del pacchetto config che il resto di Regia usa attraverso il modulo.
type (
	Config       = config.Config
	ImportResult = config.ImportResult
	Matrix       = config.Matrix
	Package      = config.Package
	Scheme       = config.Scheme
)

// Funzioni del pacchetto config che il resto di Regia usa attraverso il modulo.
var (
	ParsePackage = config.ParsePackage
)

// Tipi del pacchetto incidents che il resto di Regia usa attraverso il modulo.
type (
	ActionInput         = incidents.ActionInput
	ApplicationIncident = incidents.ApplicationIncident
	Classification      = incidents.Classification
	CrisisView          = incidents.CrisisView
	DraftVersion        = incidents.DraftVersion
	IncidentInput       = incidents.IncidentInput
	IncidentItem        = incidents.IncidentItem
	IncidentView        = incidents.IncidentView
	NoticeField         = incidents.NoticeField
	Notification        = incidents.Notification
	NotificationInput   = incidents.NotificationInput
	Postmortem          = incidents.Postmortem
	SchemeResult        = incidents.SchemeResult
)

// Costanti del pacchetto incidents che il resto di Regia usa attraverso il modulo.
const (
	DraftByAssistant = incidents.DraftByAssistant
)

// Funzioni del pacchetto incidents che il resto di Regia usa attraverso il modulo.
var (
	IncidentsOnApplication = incidents.IncidentsOnApplication
)

// Tipi del pacchetto notices che il resto di Regia usa attraverso il modulo.
type (
	DoraField         = notices.DoraField
	DoraPrefill       = notices.DoraPrefill
	DraftVersionInput = notices.DraftVersionInput
	NoticePrefill     = notices.NoticePrefill
	NotificationFix   = notices.NotificationFix
	PrefilledField    = notices.PrefilledField
)

// Variabili del pacchetto notices che il resto di Regia usa attraverso il modulo.
var (
	DoraFields  = notices.DoraFields
	DoraSources = notices.DoraSources
)

// Funzioni del pacchetto notices che il resto di Regia usa attraverso il modulo.
var (
	DoraMarkdown = notices.DoraMarkdown
	SourcesFor   = notices.SourcesFor
)

// Tipi del pacchetto risks che il resto di Regia usa attraverso il modulo.
type (
	RiskFilter   = risks.RiskFilter
	RiskInput    = risks.RiskInput
	RiskRegister = risks.RiskRegister
	RiskView     = risks.RiskView
)

// Funzioni del pacchetto risks che il resto di Regia usa attraverso il modulo.
var (
	CanLinkToProject = risks.CanLinkToProject
)

// Tipi del pacchetto overview che il resto di Regia usa attraverso il modulo.
type (
	Dashboard      = overview.Dashboard
	DeadlineReport = overview.DeadlineReport
)
