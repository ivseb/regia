package discovery

import (
	dai "regia/internal/ai/discovery"
	guidedhttp "regia/internal/api/guided"
	dsc "regia/internal/modules/discovery"
	"regia/internal/modules/knowledge"
)

// indexResponse è l'elenco delle aree di lavoro; Create dice se la persona può aprirne una.
type indexResponse struct {
	Items  []dsc.Head `json:"items"`
	Create bool       `json:"create"`
}

// historyResponse raccoglie le versioni di una fonte, di una bozza o del testo di una cosa da capire.
type historyResponse struct {
	Records []dsc.Record       `json:"records"`
	Sources []dsc.Source       `json:"sources"`
	Topics  []dsc.TopicVersion `json:"topics"`
}

// viewResponse è la scheda di un'area di lavoro con ciò che la persona può fare da lì.
type viewResponse struct {
	Production   bool               `json:"production"`
	Space        dsc.Head           `json:"space"`
	People       []dsc.Person       `json:"people"`
	Sources      []dsc.Source       `json:"sources"`
	Records      []dsc.Record       `json:"records"`
	Links        []discoveryLink    `json:"links"`
	Topics       []dsc.Topic        `json:"topics"`
	Leads        []dsc.Lead         `json:"leads"`
	Materials    []dsc.Material     `json:"materials"`
	Decisions    []dsc.Decision     `json:"decisions"`
	Needs        []dsc.Need         `json:"needs"`
	Readings     []dsc.Reading      `json:"readings"`
	Assistant    dsc.AssistantState `json:"assistant"`
	Lookups      []dsc.Lookup       `json:"lookups"`
	Picture      dsc.Picture        `json:"picture"`
	Document     dsc.DocumentState  `json:"document"`
	Replies      []dsc.Reply        `json:"replies"`
	AI           bool               `json:"ai"`
	AIReason     string             `json:"ai_reason"`
	Configure    bool               `json:"configure"`
	Repositories []string           `json:"repositories"`
	Demand       bool               `json:"demand"`
	Projects     bool               `json:"projects"`
	Knowledge    bool               `json:"knowledge"`
	Architecture bool               `json:"architecture"`
	Repository   bool               `json:"repository"`
}

// searchResponse sono le fonti che contengono il testo cercato.
type searchResponse struct {
	Hits []dsc.SourceHit `json:"hits"`
}

type startResponse struct {
	ID string `json:"id"`
}

type actionResponse struct {
	OK bool `json:"ok"`
}

type reachResponse = dsc.Reach

// editResult è l'esito di una modifica: l'identificativo e, per la pubblicazione o il trasferimento, ciò che ne è nato.
type editResult struct {
	ID        string    `json:"id"`
	Requests  *[]string `json:"requests,omitempty"`
	Project   *string   `json:"project,omitempty"`
	Duplicate bool      `json:"duplicate,omitempty"`
}

type uploadResponse struct {
	ID        string `json:"id"`
	Duplicate bool   `json:"duplicate,omitempty"`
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

type settingsAudit struct {
	CreatorMode  string        `json:"creator_mode"`
	Creators     []dsc.Creator `json:"creators"`
	Repositories []string      `json:"repositories"`
}

type overrideAudit struct {
	Reason string `json:"reason"`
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
	// Repeats sono le voci del quadro nuovo che ripetevano una cosa già chiusa.
	Repeats int `json:"repeats,omitempty"`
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

// askResponse è una domanda appena salvata nella sua conversazione: la risposta arriva dopo.
type askResponse struct {
	Chat     dsc.Chat     `json:"chat"`
	Exchange dsc.Exchange `json:"exchange"`
}

// stopResponse dice se la domanda è stata interrotta: falso se nel frattempo la risposta era arrivata.
type stopResponse struct {
	Stopped bool `json:"stopped"`
}

// tidyResponse è la proposta di riscrittura di un argomento; Rev è la revisione da cui è partita.
type tidyResponse struct {
	dai.Tidy
	Rev int `json:"rev"`
}

type prepareResponse struct {
	Questions []dai.Question `json:"questions"`
}

type chatsResponse struct {
	Items []dsc.Chat `json:"items"`
}

type chatResponse struct {
	Chat      dsc.Chat       `json:"chat"`
	Exchanges []dsc.Exchange `json:"exchanges"`
}

type suggestionsResponse struct {
	Items []dsc.Suggestion `json:"items"`
}
