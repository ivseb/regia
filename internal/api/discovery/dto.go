package discovery

import (
	"regia/internal/ai"
	guidedhttp "regia/internal/api/guided"
	"regia/internal/modules/devsecops/connectors/github"
	dsc "regia/internal/modules/discovery"
	"regia/internal/modules/knowledge"
)

// indexResponse è l'elenco delle aree di lavoro; per l'amministratore si aggiungono archivi e creatori.
type indexResponse struct {
	Items  []dsc.Head `json:"items"`
	Create bool       `json:"create"`
	Admin  bool       `json:"admin"`
}

type adminIndexResponse struct {
	indexResponse
	Repositories []string      `json:"repositories"`
	Creators     []dsc.Creator `json:"creators"`
}

// historyResponse raccoglie le versioni di una fonte, di una bozza o del testo di una cosa da capire.
type historyResponse struct {
	Records []dsc.Record       `json:"records"`
	Sources []dsc.Source       `json:"sources"`
	Topics  []dsc.TopicVersion `json:"topics"`
}

// viewResponse è la scheda di un'area di lavoro con ciò che la persona può fare da lì.
type viewResponse struct {
	ProductionScope    bool            `json:"production_scope"`
	ReleaseScope       bool            `json:"release_scope"`
	Space              dsc.Head        `json:"space"`
	People             []dsc.Person    `json:"people"`
	Sources            []dsc.Source    `json:"sources"`
	Records            []dsc.Record    `json:"records"`
	Links              []discoveryLink `json:"links"`
	Topics             []dsc.Topic     `json:"topics"`
	Leads              []dsc.Lead      `json:"leads"`
	Materials          []dsc.Material  `json:"materials"`
	Decisions          []dsc.Decision  `json:"decisions"`
	Needs              []dsc.Need      `json:"needs"`
	AI                 bool            `json:"ai"`
	AIReason           string          `json:"ai_reason"`
	Configure          bool            `json:"configure"`
	Repositories       []string        `json:"repositories"`
	SourceTargets      github.Targets  `json:"source_targets"`
	Demand             bool            `json:"demand"`
	Projects           bool            `json:"projects"`
	Knowledge          bool            `json:"knowledge"`
	Architecture       bool            `json:"architecture"`
	Repository         bool            `json:"repository"`
	VulnerabilityScope bool            `json:"vulnerability_scope"`
}

// searchResponse sono le fonti che contengono il testo cercato.
type searchResponse struct {
	Hits []dsc.SourceHit `json:"hits"`
}

// editResult è l'esito di una modifica: l'identificativo e, per la pubblicazione o il trasferimento, ciò che ne è nato.
type editResult struct {
	ID       string    `json:"id"`
	Requests *[]string `json:"requests,omitempty"`
	Project  *string   `json:"project,omitempty"`
}

type duplicateResult struct {
	ID        string `json:"id"`
	Duplicate bool   `json:"duplicate"`
}

type knowledgeHits struct {
	Hits []knowledge.SearchHit `json:"hits"`
}

type applicationMatches struct {
	Matches []guidedhttp.GuideMatch `json:"matches"`
}

// Contenuto del registro: ogni azione sulla Discovery scrive solo i campi che la riguardano.

type startAudit struct {
	Member string `json:"member"`
}

type overrideAudit struct {
	Reason  string `json:"reason"`
	Minutes int    `json:"minutes"`
}

type repositoryFilesAudit struct {
	Files int `json:"files"`
}

type repositoryCommitAudit struct {
	Commit string `json:"commit"`
}

type assistantAudit struct {
	Tokens  int64 `json:"tokens"`
	Sources int   `json:"sources"`
}

type holderAudit struct {
	Member string `json:"member"`
	Group  string `json:"group"`
	Unit   string `json:"unit"`
}

type editAudit struct {
	Entry      string       `json:"entry,omitempty"`
	Version    int          `json:"version,omitempty"`
	Access     string       `json:"access,omitempty"`
	Assignment string       `json:"assignment,omitempty"`
	Holder     *holderAudit `json:"holder,omitempty"`
	Reason     string       `json:"reason,omitempty"`
}

type assignmentAudit struct {
	DiscoveryID  string  `json:"discovery_id"`
	Reason       string  `json:"reason"`
	RoleID       string  `json:"role_id,omitempty"`
	Until        *string `json:"until,omitempty"`
	Origin       string  `json:"origin,omitempty"`
	MemberID     string  `json:"member_id"`
	GroupID      string  `json:"group_id"`
	HolderUnitID string  `json:"holder_unit_id"`
}

// Risposte dell'assistente.

type evidenceResponse struct {
	Evidence discoveryEvidence `json:"evidence"`
	Snapshot string            `json:"snapshot"`
}

type partialResponse struct {
	Remaining int     `json:"remaining"`
	Partial   bool    `json:"partial"`
	Cost      float64 `json:"cost"`
	Tokens    int64   `json:"tokens"`
}

type resultResponse struct {
	Result   ai.DiscoveryOutput `json:"result"`
	Labels   []string           `json:"labels"`
	Personal bool               `json:"personal"`
	Cost     float64            `json:"cost"`
	Tokens   int64              `json:"tokens"`
}
