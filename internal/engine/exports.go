package engine

import (
	"context"

	"regia/internal/engine/automation"
	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/facts"
	"regia/internal/engine/fields"
	"regia/internal/engine/lifecycle"
	"regia/internal/engine/process"
	"regia/internal/engine/search"
	"regia/internal/engine/visibility"
)

// Tipi del pacchetto core che il resto di Regia usa attraverso il modulo.
type (
	Action                  = core.Action
	ActionCheck             = core.ActionCheck
	ActionField             = core.ActionField
	ActionSchema            = core.ActionSchema
	Actor                   = core.Actor
	ApplicationChangedEvent = core.ApplicationChangedEvent
	Bundle                  = core.Bundle
	Condition               = core.Condition
	Element                 = core.Element
	ElementLink             = core.ElementLink
	LinkSetting             = core.LinkSetting
	ReviewSetting           = core.ReviewSetting
	ReviewSettingsFuncs     = core.ReviewSettingsFuncs
	LinkState               = core.LinkState
	FactInfo                = core.FactInfo
	Facts                   = core.Facts
	FieldsChangedEvent      = core.FieldsChangedEvent
	Gate                    = core.Gate
	GateItem                = core.GateItem
	Phase                   = core.Phase
	Problem                 = core.Problem
	ProcessRef              = core.ProcessRef
	QueryField              = core.QueryField
	Remedy                  = core.Remedy
	Rule                    = core.Rule
	State                   = core.State
	Tag                     = core.Tag
	Flow                    = core.Flow
	Transition              = core.Transition
	TransitionEvent         = core.TransitionEvent
	TransitionStep          = core.TransitionStep
	TransitionWarning       = core.TransitionWarning
	TypeInfo                = core.TypeInfo
	ValidationError         = core.ValidationError
	VariantChangedEvent     = core.VariantChangedEvent
	Workflow                = core.Workflow
)

// Costanti del pacchetto core che il resto di Regia usa attraverso il modulo.
const (
	ActionSetPhase       = core.ActionSetPhase
	AuxNumberBase        = core.AuxNumberBase
	LinkCreate           = core.LinkCreate
	LinkMove             = core.LinkMove
	LinkWait             = core.LinkWait
	MeaningAccepted      = core.MeaningAccepted
	MeaningApproval      = core.MeaningApproval
	MeaningApproved      = core.MeaningApproved
	MeaningAssessment    = core.MeaningAssessment
	MeaningClosure       = core.MeaningClosure
	MeaningDraft         = core.MeaningDraft
	MeaningExecution     = core.MeaningExecution
	MeaningPlanning      = core.MeaningPlanning
	MeaningPriority      = core.MeaningPriority
	MeaningSent          = core.MeaningSent
	MeaningTakenInCharge = core.MeaningTakenInCharge
)

// Variabili del pacchetto core che il resto di Regia usa attraverso il modulo.
var (
	ErrConflict  = core.ErrConflict
	ErrForbidden = core.ErrForbidden
	ErrNoEffect  = core.ErrNoEffect
	ErrNotFound  = core.ErrNotFound
	RefPrefixes  = core.RefPrefixes
)

// SharedRead legge un dato una volta sola nei giri aperti con WithSharedReads.
func SharedRead[T any](ctx context.Context, key any, load func() (T, error)) (T, error) {
	return core.SharedRead(ctx, key, load)
}

// Funzioni del pacchetto core che il resto di Regia usa attraverso il modulo.
var (
	DateInvalid        = core.DateInvalid
	Duplicate          = core.Duplicate
	EnsureRefPrefixes  = core.EnsureRefPrefixes
	GateRemedy         = core.GateRemedy
	HasErrors          = core.HasErrors
	HasSharedReads     = core.HasSharedReads
	Invalid            = core.Invalid
	InvalidCode        = core.InvalidCode
	InvalidParams      = core.InvalidParams
	InvalidValue       = core.InvalidValue
	LoadType           = core.LoadType
	MeaningOf          = core.MeaningOf
	MustCondition      = core.MustCondition
	NotFound           = core.NotFound
	OutOfRange         = core.OutOfRange
	ParseCondition     = core.ParseCondition
	PathIndex          = core.PathIndex
	PhaseNameByMeaning = core.PhaseNameByMeaning
	PreviousKeys       = core.PreviousKeys
	Required           = core.Required
	ReservedSpaceKey   = core.ReservedSpaceKey
	ResolveMeaning     = core.ResolveMeaning
	StateByMeaning     = core.StateByMeaning
	BeforeMeaning      = core.BeforeMeaning
	StateLabels        = core.StateLabels
	TooLong            = core.TooLong
	WithFactKeys       = core.WithFactKeys
	WithSharedReads    = core.WithSharedReads
)

// InvalidParam inserisce il valore scalare nel dizionario di traduzione dell'errore. È una funzione
// generica, quindi non si può riesportare come variabile.
func InvalidParam[T core.ValidationValue](code, field, name string, value T, format string, args ...any) error {
	return core.InvalidParam(code, field, name, value, format, args...)
}

// InvalidParamPair è InvalidParam per due valori, anche di tipo diverso.
func InvalidParamPair[A, B core.ValidationValue](code, field, key1 string, val1 A, key2 string, val2 B, format string, args ...any) error {
	return core.InvalidParamPair(code, field, key1, val1, key2, val2, format, args...)
}

// Tipi del pacchetto config che il resto di Regia usa attraverso il modulo.
type (
	ByAdmin           = config.ByAdmin
	CalendarInput     = config.CalendarInput
	CalendarList      = config.CalendarList
	CalendarPreview   = config.CalendarPreview
	CalendarView      = config.CalendarView
	ConfigMine        = config.ConfigMine
	ConfigMineArea    = config.ConfigMineArea
	ConfigObject      = config.ConfigObject
	ConfigOwner       = config.ConfigOwner
	ConfigOwnerFilter = config.ConfigOwnerFilter
	ConfigOwnerInput  = config.ConfigOwnerInput
	ConfigScope       = config.ConfigScope
	Decision          = config.Decision
	FourEyes          = config.FourEyes
	Proposal          = config.Proposal
	ProposalFilter    = config.ProposalFilter
	Sensitive         = config.Sensitive
	SensitiveChange   = config.SensitiveChange
	SensitiveSettings = config.SensitiveSettings
	Submission        = config.Submission
)

// Costanti del pacchetto config che il resto di Regia usa attraverso il modulo.
const (
	AreaApprovals      = config.AreaApprovals
	AreaDevsecops      = config.AreaDevsecops
	AreaDocuments      = config.AreaDocuments
	AreaGovernance     = config.AreaGovernance
	AreaOrganization   = config.AreaOrganization
	AreaPortal         = config.AreaPortal
	AreaProcesses      = config.AreaProcesses
	AreaRequirements   = config.AreaRequirements
	AreaReviews        = config.AreaReviews
	KindApprovalPolicy = config.KindApprovalPolicy
	KindGovernanceBody = config.KindGovernanceBody
	KindPortalEntry    = config.KindPortalEntry
	KindProcess        = config.KindProcess
	KindReqCatalog     = config.KindReqCatalog
	KindReviewTemplate = config.KindReviewTemplate
	KindReviewType     = config.KindReviewType
	PermProcessAdmin   = config.PermProcessAdmin
)

// Variabili del pacchetto config che il resto di Regia usa attraverso il modulo.
var (
	AreaKinds         = config.AreaKinds
	ErrProposalClosed = config.ErrProposalClosed
	ErrProposalStale  = config.ErrProposalStale
)

// Funzioni del pacchetto config che il resto di Regia usa attraverso il modulo.
var (
	ActsAsAdmin              = config.ActsAsAdmin
	AddActivity              = config.AddActivity
	AddConfigOwner           = config.AddConfigOwner
	ByAdminReasonOf          = config.ByAdminReasonOf
	CanConfigure             = config.CanConfigure
	ConfAdminPending         = config.ConfAdminPending
	ConfigObjectEntityIDs    = config.ConfigObjectEntityIDs
	ConfigObjects            = config.ConfigObjects
	ConfigOf                 = config.ConfigOf
	ConfigOwnerLabels        = config.ConfigOwnerLabels
	CustomFieldNames         = config.CustomFieldNames
	DeleteCalendar           = config.DeleteCalendar
	ErrByAdminReason         = config.ErrByAdminReason
	ErrByAdminReasonFor      = config.ErrByAdminReasonFor
	FieldChanges             = config.FieldChanges
	GroupMembers             = config.GroupMembers
	GroupWho                 = config.GroupWho
	InPlaceOfRole            = config.InPlaceOfRole
	IsUUID                   = config.IsUUID
	ListCalendars            = config.ListCalendars
	ListConfigOwners         = config.ListConfigOwners
	LoadConfigScope          = config.LoadConfigScope
	LoadProcessDraft         = config.LoadProcessDraft
	MemberDisplayName        = config.MemberDisplayName
	NamesShort               = config.NamesShort
	NewFourEyes              = config.NewFourEyes
	PreviewCalendar          = config.PreviewCalendar
	ProcessName              = config.ProcessName
	ProcessVersionDefinition = config.ProcessVersionDefinition
	PublishedProcessNumber   = config.PublishedProcessNumber
	QueueAdminReview         = config.QueueAdminReview
	RecordByAdmin            = config.RecordByAdmin
	RecordConfAdminRead      = config.RecordConfAdminRead
	RemoveConfigOwner        = config.RemoveConfigOwner
	RequireAnyConfigure      = config.RequireAnyConfigure
	RequireAnyConfigureArea  = config.RequireAnyConfigureArea
	RequireConfigure         = config.RequireConfigure
	RoleHolders              = config.RoleHolders
	SaveCalendar             = config.SaveCalendar
	StakeholderRoleName      = config.StakeholderRoleName
	WithByAdminReason        = config.WithByAdminReason
)

// Tipi del pacchetto visibility che il resto di Regia usa attraverso il modulo.
type (
	Confidentiality       = visibility.Confidentiality
	NamedKey              = visibility.NamedKey
	RoleCaps              = visibility.RoleCaps
	SpaceRights           = visibility.SpaceRights
	StakeholderRoleChoice = visibility.StakeholderRoleChoice
	TypeReadError         = visibility.TypeReadError
)

// Costanti del pacchetto visibility che il resto di Regia usa attraverso il modulo.
const (
	CapCreatesProject   = visibility.CapCreatesProject
	CapEditsDemand      = visibility.CapEditsDemand
	CapVerifiesEstimate = visibility.CapVerifiesEstimate
	CapManagesDocuments = visibility.CapManagesDocuments
	CapPlans            = visibility.CapPlans
	CapPlansPart        = visibility.CapPlansPart
)

// Funzioni del pacchetto visibility che il resto di Regia usa attraverso il modulo.
var (
	ApprovalPolicyRoles    = visibility.ApprovalPolicyRoles
	CanReadType            = visibility.CanReadType
	ConfHidden             = visibility.ConfHidden
	ConfLabel              = visibility.ConfLabel
	ConfidentialHiddenFrom = visibility.ConfidentialHiddenFrom
	ConfidentialHolderOK   = visibility.ConfidentialHolderOK
	DefaultCapsJSON        = visibility.DefaultCapsJSON
	DefaultCapsOf          = visibility.DefaultCapsOf
	ElementRefVisible      = visibility.ElementRefVisible
	GroupExists            = visibility.GroupExists
	HasRole                = visibility.HasRole
	HasRoleAmong           = visibility.HasRoleAmong
	HasRoleWith            = visibility.HasRoleWith
	IsBodyPerson           = visibility.IsBodyPerson
	IsConfidential         = visibility.IsConfidential
	IsCustomType           = visibility.IsCustomType
	IsTeamLeadOf           = visibility.IsTeamLeadOf
	MarshalRoleCaps        = visibility.MarshalRoleCaps
	ParseRoleCaps          = visibility.ParseRoleCaps
	ProjectRoles           = visibility.ProjectRoles
	ProtectType            = visibility.ProtectType
	ReadPermissionOf       = visibility.ReadPermissionOf
	RoleCapsOf             = visibility.RoleCapsOf
	RoleLosers             = visibility.RoleLosers
	RolesWith              = visibility.RolesWith
	StakeholderRoleChoices = visibility.StakeholderRoleChoices
	TypeReadSQL            = visibility.TypeReadSQL
	WithRoleReason         = visibility.WithRoleReason
	WritesOn               = visibility.WritesOn
)

// Tipi del pacchetto fields che il resto di Regia usa attraverso il modulo.
type (
	AssocInput       = fields.AssocInput
	BundleField      = fields.BundleField
	Correction       = fields.Correction
	CorrectionEffect = fields.CorrectionEffect
	LockedValue      = fields.CorrectionValue
	FieldCatalog     = fields.FieldCatalog
	FieldConfig      = fields.FieldConfig
	FieldDef         = fields.FieldDef
	FieldSettings    = fields.FieldSettings
	FieldInput       = fields.FieldInput
	FieldLock        = fields.FieldLock
	FieldsBundle     = fields.FieldsBundle
	ImportReport     = fields.ImportReport
	LockableData     = fields.LockableData
	OptionInput      = fields.OptionInput
	OptionView       = fields.OptionView
	TypeLockItem     = fields.TypeLockItem
	TypeLocks        = fields.TypeLocks
)

// Costanti del pacchetto fields che il resto di Regia usa attraverso il modulo.
const (
	FieldsBundleFormat = fields.FieldsBundleFormat
	RequesterLockKey   = fields.RequesterLockKey
)

// Funzioni del pacchetto fields che il resto di Regia usa attraverso il modulo.
var (
	IndexValues       = fields.IndexValues
	LockableOf        = fields.LockableOf
	ParseDuration     = fields.ParseDuration
	ParseFieldsBundle = fields.ParseFieldsBundle
	TypeFieldDefs     = fields.TypeFieldDefs
)

// Tipi del pacchetto facts che il resto di Regia usa attraverso il modulo.
type (
	ConditionCount = facts.ConditionCount
	FieldView      = facts.FieldView
	GateResult     = facts.GateResult
)

// Funzioni del pacchetto facts che il resto di Regia usa attraverso il modulo.
var (
	PageLabels         = facts.PageLabels
	PrefixedFieldFacts = facts.PrefixedFieldFacts
)

// Tipi del pacchetto element che il resto di Regia usa attraverso il modulo.
type (
	Activity        = element.Activity
	HistoryPage     = element.HistoryPage
	CreateInput     = element.CreateInput
	DeletionBlocker = element.DeletionBlocker
	LinkedElement   = element.LinkedElement
	Links           = element.Links
)

// Funzioni del pacchetto element che il resto di Regia usa attraverso il modulo.
var (
	AttachTags             = element.AttachTags
	CountElementRelations  = element.CountElementRelations
	DeleteElementRelations = element.DeleteElementRelations
	ElementHistoryBlockers = element.ElementHistoryBlockers
	EnsureBaseRelations    = element.EnsureBaseRelations
	History                = element.History
	LastStateChange        = element.LastStateChange
	MarkElementDeleted     = element.MarkElementDeleted
	RunOf                  = element.RunOf
	TagsOf                 = element.TagsOf
	WritesElement          = element.WritesElement
	OwnerUnit              = element.OwnerUnit
)

// Tipi del pacchetto automation che il resto di Regia usa attraverso il modulo.
type (
	AutomationRun       = automation.AutomationRun
	AutomationRunFilter = automation.AutomationRunFilter
	AutomationSettings  = automation.AutomationSettings
	FieldChoice         = automation.FieldChoice
	OrgRule             = automation.OrgRule
	OrgRuleInput        = automation.OrgRuleInput
	OrgRuleList         = automation.OrgRuleList
	RulePreview         = automation.RulePreview
	RuleRunItem         = automation.RuleRunItem
	TransitionOpts      = automation.TransitionOpts
	UpdateInput         = automation.UpdateInput
)

// Costanti del pacchetto automation che il resto di Regia usa attraverso il modulo.
const (
	OrgApprovalOpened = automation.OrgApprovalOpened
)

// Variabili del pacchetto automation che il resto di Regia usa attraverso il modulo.
var (
	SystemReader = automation.SystemReader
)

// Funzioni del pacchetto automation che il resto di Regia usa attraverso il modulo.
var (
	GetAutomationSettings = automation.GetAutomationSettings
	SetAutomationSettings = automation.SetAutomationSettings
	SetStakeholder        = automation.SetStakeholder
	TenantLocation        = automation.TenantLocation
)

// Tipi del pacchetto process che il resto di Regia usa attraverso il modulo.
type (
	BudgetCheck     = process.BudgetCheck
	ConditionCheck  = process.ConditionCheck
	Guide           = process.Guide
	GuideInput      = process.GuideInput
	InForcePatch    = process.InForcePatch
	MetaField       = process.MetaField
	MigrationInput  = process.MigrationInput
	MigrationPlan   = process.MigrationPlan
	PhaseMove       = process.PhaseMove
	ProcessCatalog  = process.ProcessCatalog
	ProcessInfo     = process.ProcessInfo
	ProcessInput    = process.ProcessInput
	ProcessMeta     = process.ProcessMeta
	ProcessProposal = process.ProcessProposal
	ProposalResult  = process.ProposalResult
	PublishInput    = process.PublishInput
	PublishPreview  = process.PublishPreview
	TransitionRule  = process.TransitionRule
	TypeConfig      = process.TypeConfig
	TypeCreate      = process.TypeCreate
	VersionChanges  = process.VersionChanges
	TypeName        = process.TypeName
	TypeUpdate      = process.TypeUpdate
	VariantNotice   = process.VariantNotice
	VersionNotice   = process.VersionNotice
)

// Costanti del pacchetto process che il resto di Regia usa attraverso il modulo.
const (
	BundleFormat = process.BundleFormat
	ConfirmStart = process.ConfirmStart
	ModeAuto     = process.ModeAuto
	ModeStay     = process.ModeStay
)

// Variabili del pacchetto process che il resto di Regia usa attraverso il modulo.
var (
	CreatableModules      = process.CreatableModules
	CriticalityValueNames = process.CriticalityValueNames
	// CriticalityAliases sono i nomi italiani dei livelli di criticità che le condizioni riconoscono oltre al codice.
	CriticalityAliases = process.CriticalityAliases
)

// Funzioni del pacchetto process che il resto di Regia usa attraverso il modulo.
var (
	ChangedExits          = process.ChangedExits
	DecodeDefinition      = process.DecodeDefinition
	DefaultTransitionRule = process.DefaultTransitionRule
	Lifecycle             = process.Lifecycle
	ParseBundle           = process.ParseBundle
	RuleFits              = process.RuleFits
	WithoutGroupActions   = process.WithoutGroupActions
	ParseVigoreDate       = process.ParseVigoreDate
	RuleProblem           = process.RuleProblem
	RuleType              = process.RuleType
	TypeNames             = process.TypeNames
)

// Tipi del pacchetto lifecycle che il resto di Regia usa attraverso il modulo.
type (
	AdvanceStep       = lifecycle.AdvanceStep
	ClearNeed         = lifecycle.ClearNeed
	CorrectPhaseInput = lifecycle.CorrectPhaseInput
	ErrConfirmChange  = lifecycle.ErrConfirmChange
	PhaseCorrection   = lifecycle.PhaseCorrection
	ResumeOffer       = lifecycle.ResumeOffer
	ResumeResult      = lifecycle.ResumeResult
	Stakeholder       = lifecycle.Stakeholder
	Passage           = lifecycle.Passage
	TransitionView    = lifecycle.TransitionView
)

// Costanti del pacchetto lifecycle che il resto di Regia usa attraverso il modulo.
const (
	AdvanceResubmit = lifecycle.AdvanceResubmit
	AdvanceStart    = lifecycle.AdvanceStart
	AdvanceTake     = lifecycle.AdvanceTake
)

// Variabili del pacchetto lifecycle che il resto di Regia usa attraverso il modulo.
var (
	ErrMovedOn = lifecycle.ErrMovedOn
)

// Funzioni del pacchetto lifecycle che il resto di Regia usa attraverso il modulo.
var (
	IsTakeStep        = lifecycle.IsTakeStep
	RemoveStakeholder = lifecycle.RemoveStakeholder
	Stakeholders      = lifecycle.Stakeholders
	RolesHeldBy       = lifecycle.RolesHeldBy
)

// Tipi del pacchetto search che il resto di Regia usa attraverso il modulo.
type (
	FieldInfo   = search.FieldInfo
	Page        = search.Page
	QueryError  = search.QueryError
	Suggestion  = search.Suggestion
	Suggestions = search.Suggestions
)

// Variabili del pacchetto search che il resto di Regia usa attraverso il modulo.
var (
	ImpactRelations = search.ImpactRelations
)

// Funzioni del pacchetto search che il resto di Regia usa attraverso il modulo.
var (
	ProgramItems = search.ProgramItems
)
