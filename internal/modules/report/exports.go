package report

import (
	"regia/internal/modules/report/charts"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/dashboard"
	"regia/internal/modules/report/indicators"
	"regia/internal/modules/report/portal"
	"regia/internal/modules/report/status"
)

// Tipi del pacchetto core che il resto di Regia usa attraverso il modulo.
type (
	CostData      = core.CostData
	Measure       = core.Measure
	MeasureEnv    = core.MeasureEnv
	MeasureParam  = core.MeasureParam
	MeasureResult = core.MeasureResult
	ProjRef       = core.ProjRef
	ProjectData   = core.ProjectData
	Report        = core.Report
	Settings      = core.Settings
	SettingsInput = core.SettingsInput
	Snapshot      = core.Snapshot
	TaskRef       = core.TaskRef
)

// Funzioni del pacchetto core che il resto di Regia usa attraverso il modulo.
var (
	GetSettings          = core.GetSettings
	LatestStatusReportID = core.LatestStatusReportID
)

// Tipi del pacchetto status che il resto di Regia usa attraverso il modulo.
type (
	AskUpdateResult = status.AskUpdateResult
	Comparison      = status.Comparison
	Input           = status.Input
	List            = status.List
	Prefill         = status.Prefill
	ScheduleInput   = status.ScheduleInput
)

// Funzioni del pacchetto status che il resto di Regia usa attraverso il modulo.
var (
	Markdown = status.Markdown
)

// Tipi del pacchetto indicators che il resto di Regia usa attraverso il modulo.
type (
	IndicatorInput = indicators.IndicatorInput
	IndicatorView  = indicators.IndicatorView
)

// Costanti del pacchetto indicators che il resto di Regia usa attraverso il modulo.
const (
	NoteIncomplete = indicators.NoteIncomplete
	ParamBool      = indicators.ParamBool
	ParamEnumList  = indicators.ParamEnumList
)

// Funzioni del pacchetto indicators che il resto di Regia usa attraverso il modulo.
var (
	CanConfigureIndicators = indicators.CanConfigureIndicators
	MeasureBool            = indicators.MeasureBool
	PList                  = indicators.PList
	ProvisionIndicators    = indicators.ProvisionIndicators
	StarterKeys            = indicators.StarterKeys
	IndicatorsForPerson    = indicators.ForPerson
)

// Tipi del pacchetto dashboard che il resto di Regia usa attraverso il modulo.
type (
	Filter    = dashboard.Filter
	Home      = dashboard.Home
	HomeInput = dashboard.HomeInput
	PanelPref = dashboard.PanelPref
)

// Variabili del pacchetto dashboard che il resto di Regia usa attraverso il modulo.
var (
	HomeViews = dashboard.HomeViews
	Panels    = dashboard.Panels
)

// Costanti del pacchetto dashboard che il resto di Regia usa attraverso il modulo.
const (
	HomeRequests = dashboard.HomeRequests
	HomeProjects = dashboard.HomeProjects
	HomeReleases = dashboard.HomeReleases
	HomeSecurity = dashboard.HomeSecurity
)

// Tipi del pacchetto charts che il resto di Regia usa attraverso il modulo.
type (
	ChartData       = charts.Data
	ChartGroup      = charts.Group
	ChartHours      = charts.Hours
	ChartHoursScope = charts.HoursScope
	ChartItem       = charts.Item
	ChartOption     = charts.Option
	ChartProject    = charts.Project
	ChartRelease    = charts.Release
	ChartSpec       = charts.Spec
)

// Costanti del pacchetto charts che il resto di Regia usa attraverso il modulo.
const (
	ChartByApplication         = charts.ByApplication
	ChartByMonth               = charts.ByMonth
	ChartBySeverity            = charts.BySeverity
	ChartByType                = charts.ByType
	ChartByTeam                = charts.ByTeam
	ChartEarlierMonths         = charts.EarlierMonths
	ChartMaxItems              = charts.MaxItems
	ChartMeasureAge            = charts.MeasureAge
	ChartMeasureCost           = charts.MeasureCost
	ChartMeasureEstimate       = charts.MeasureEstimate
	ChartOutcomeGood           = charts.OutcomeGood
	ChartSourceHours           = charts.SourceHours
	ChartSourceProjects        = charts.SourceProjects
	ChartSourceReleases        = charts.SourceReleases
	ChartSourceRequests        = charts.SourceRequests
	ChartSourceVulnerabilities = charts.SourceVulnerabilities
)

// Funzioni del pacchetto charts che il resto di Regia usa attraverso il modulo.
var (
	ChartFillMonths   = charts.FillMonths
	ChartFromHours    = charts.HoursChart
	ChartFromProjects = charts.Projects
	ChartFromReleases = charts.Releases
	ChartMonthRange   = charts.MonthRange
	ChartMonthStart   = charts.MonthStart
)

// Tipi del pacchetto portal che il resto di Regia usa attraverso il modulo.
type (
	CampaignResult      = portal.CampaignResult
	CatalogConfig       = portal.CatalogConfig
	Choice              = portal.Choice
	Clarification       = portal.Clarification
	ClarifyView         = portal.ClarifyView
	CloseAsk            = portal.CloseAsk
	Draft               = portal.Draft
	DraftFile           = portal.DraftFile
	DraftFileBlob       = portal.DraftFileBlob
	DraftInput          = portal.DraftInput
	Entry               = portal.Entry
	EntryForm           = portal.EntryForm
	EntryInput          = portal.EntryInput
	EntryPatch          = portal.EntryPatch
	EntryPreview        = portal.EntryPreview
	NamedField          = portal.NamedField
	NudgeResult         = portal.NudgeResult
	Portal              = portal.Portal
	PortalEditInput     = portal.PortalEditInput
	PortalRequest       = portal.PortalRequest
	PortalSettings      = portal.PortalSettings
	PortalSettingsInput = portal.PortalSettingsInput
	SimilarRequest      = portal.SimilarRequest
	SimilarFound        = portal.SimilarFound
)

// Funzioni del pacchetto portal che il resto di Regia usa attraverso il modulo.
var (
	CloseTarget              = portal.CloseTarget
	FieldChoices             = portal.FieldChoices
	MarkGuidedDraftPublished = portal.MarkGuidedDraftPublished
	ReviewTypeChoices        = portal.ReviewTypeChoices
)
