package work

import (
	"regia/internal/modules/work/board"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/epic"
	"regia/internal/modules/work/items"
	"regia/internal/modules/work/sprint"
	"regia/internal/modules/work/teams"
	"regia/internal/modules/work/timesheet"
)

// Costanti del pacchetto core che il resto di Regia usa attraverso il modulo.
const (
	FieldCriteria = core.FieldCriteria
	FieldEstimate = core.FieldEstimate
	FieldPoints   = core.FieldPoints
	FieldPriority = core.FieldPriority
	RelPlannedIn  = core.RelPlannedIn
	RequestType   = core.RequestType
	TypeStory     = core.TypeStory
)

// Funzioni del pacchetto core che il resto di Regia usa attraverso il modulo.
var (
	FillRanks = core.FillRanks
)

// Tipi del pacchetto teams che il resto di Regia usa attraverso il modulo.
type (
	Absence          = teams.Absence
	AbsenceInput     = teams.AbsenceInput
	SpaceInput       = teams.SpaceInput
	TeamMemberInput  = teams.TeamMemberInput
	TeamSpace        = teams.TeamSpace
	TeamView         = teams.TeamView
	TeamWithoutSpace = teams.TeamWithoutSpace
)

// Funzioni del pacchetto teams che il resto di Regia usa attraverso il modulo.
var (
	EnsureTeamSpace = teams.EnsureTeamSpace
	ProposeKey      = teams.ProposeKey
)

// Tipi del pacchetto epic che il resto di Regia usa attraverso il modulo.
type (
	Delivery = epic.Delivery
	EpicView = epic.EpicView
	Progress = epic.Progress
)

// Funzioni del pacchetto epic che il resto di Regia usa attraverso il modulo.
var (
	EpicsOfWorkPackage  = epic.EpicsOfWorkPackage
	EpicsOfWorkPackages = epic.EpicsOfWorkPackages
	ProgressOf          = epic.ProgressOf
	ProgressOfEach      = epic.ProgressOfEach
)

// Tipi del pacchetto items che il resto di Regia usa attraverso il modulo.
type (
	BulkContext   = items.BulkContext
	BulkInput     = items.BulkInput
	BulkResult    = items.BulkResult
	DeleteInfo    = items.DeleteInfo
	ElementLabels = items.ElementLabels
	ItemInput     = items.ItemInput
	LabelUse      = items.LabelUse
	LastBulk      = items.LastBulk
	MoveInfo      = items.MoveInfo
	MyItem        = items.MyItem
	PlanItem      = items.PlanItem
	TypeChoice    = items.TypeChoice
	UndoResult    = items.UndoResult
)

// Tipi del pacchetto timesheet che il resto di Regia usa attraverso il modulo.
type (
	ActivityHours     = timesheet.ActivityHours
	ActivityQuery     = timesheet.ActivityQuery
	CellInput         = timesheet.CellInput
	CellsResult       = timesheet.CellsResult
	DecideInput       = timesheet.DecideInput
	PendingWeek       = timesheet.PendingWeek
	ReportGroup       = timesheet.ReportGroup
	TimeFilter        = timesheet.TimeFilter
	TimeInput         = timesheet.TimeInput
	TimeRecords       = timesheet.TimeRecords
	TimeReport        = timesheet.TimeReport
	TimeSettings      = timesheet.TimeSettings
	TimeSettingsInput = timesheet.TimeSettingsInput
	TimeSummary       = timesheet.TimeSummary
	Timesheet         = timesheet.Timesheet
)

// Funzioni del pacchetto timesheet che il resto di Regia usa attraverso il modulo.
var (
	CheckDayOpen = timesheet.CheckDayOpen
	HoursOf      = timesheet.HoursOf
	MergeCosts   = timesheet.MergeCosts
	ParseMinutes = timesheet.ParseMinutes
)

// Tipi del pacchetto board che il resto di Regia usa attraverso il modulo.
type (
	Board         = board.Board
	BoardColumn   = board.BoardColumn
	BoardConfig   = board.BoardConfig
	BoardModel    = board.BoardModel
	BoardPreview  = board.BoardPreview
	BoardQuery    = board.BoardQuery
	BoardSettings = board.BoardSettings
	MoveInput     = board.MoveInput
	MoveResult    = board.MoveResult
	PreviewInput  = board.PreviewInput
)

// Funzioni del pacchetto board che il resto di Regia usa attraverso il modulo.
var (
	ModelSettings = board.ModelSettings
	Models        = board.Models
)

// PlanFilter restringe board e backlog alle voci dei piani di rilascio scelti.
type PlanFilter = core.PlanFilter

// Tipi del pacchetto sprint che il resto di Regia usa attraverso il modulo.
type (
	Backlog     = sprint.Backlog
	BacklogPage = sprint.BacklogPage
	Burndown    = sprint.Burndown
	SprintInput = sprint.SprintInput
)
