package config

import (
	"time"

	"regia/internal/engine/internal/controlsql"
	"regia/internal/platform/sqlval"
)

// uuidOrNil passa NULL al posto di un identificativo che non è un UUID (attori di sistema, chiavi
// storiche): le colonne «proposto da» e «deciso da» accettano solo UUID veri.
func uuidOrNil(id string) *string {
	if IsUUID(id) {
		return &id
	}
	return nil
}

// proposalFromRow trasforma la riga letta dal database nella proposta che l'API restituisce; il
// numero di campi e i tipi delle tre letture (elenco, dettaglio, dettaglio con blocco) coincidono.
func proposalFromRow(r controlsql.ProposalByIDRow) proposalRow {
	return proposalRow{
		Proposal: Proposal{
			ID: r.ID, SensitiveKind: r.SensitiveKind, Area: r.Area, Kind: r.Kind, Key: r.Key, Title: r.Title,
			Status: r.Status, ProposedBy: r.ProposedBy, ProposedByID: r.ProposedByID, ProposedAt: r.ProposedAt,
			DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt, DecisionNote: r.DecisionNote,
			Changes: r.Changes, Before: r.Before,
		},
		payload: r.Payload,
		base:    r.Base,
	}
}

// configKeyName raccoglie le righe (chiave, nome) che le letture degli oggetti assegnabili
// restituiscono, una per tipo di oggetto, con la stessa forma.
type configKeyName interface {
	~struct {
		Key  string
		Name string
	}
}

// configObjectsOf trasforma le righe di un tipo di oggetto in oggetti assegnabili dell'area.
func configObjectsOf[R configKeyName](area, kind string, rows []R, err error) ([]ConfigObject, error) {
	out := make([]ConfigObject, 0, len(rows))
	for _, r := range rows {
		k := struct {
			Key  string
			Name string
		}(r)
		out = append(out, ConfigObject{Area: area, Kind: kind, Key: k.Key, Name: k.Name})
	}
	return out, err
}

// configOwnerFromRow: le due letture degli incarichi (elenco e singolo) restituiscono righe identiche.
func configOwnerFromRow(r controlsql.ListConfigOwnersRow) ConfigOwner {
	return ConfigOwner{
		ID: r.ID, Area: sqlval.Deref(r.Area), Kind: sqlval.Deref(r.Kind), Key: sqlval.Deref(r.Key),
		GroupID: r.GroupID, Group: r.GroupName, MemberID: r.MemberID, Member: r.MemberName,
		HolderUnitID: r.HolderUnitID, Unit: r.UnitName, People: int(r.People), Note: r.Note,
		CreatedAt: r.CreatedAt, CreatedBy: r.CreatedBy,
	}
}

// ConfigOwnerAudit è il contenuto del registro per l'assegnazione e la revoca di un incarico di gestore.
type ConfigOwnerAudit struct {
	Area          string  `json:"area"`
	Assignment    string  `json:"assignment"`
	ByAdminReason string  `json:"by_admin_reason,omitempty"`
	Group         *string `json:"group"`
	HolderUnit    *string `json:"holder_unit"`
	Key           string  `json:"key"`
	Kind          string  `json:"kind"`
	Member        *string `json:"member"`
}

// Contenuti della storia, del registro e delle notifiche delle correzioni, dei quattro occhi e della
// riservatezza: stesse chiavi di prima, tipi fissi.

// PhaseCorrectedAdded è la voce di storia della fase di arrivo di una correzione di fase.
type PhaseCorrectedAdded struct {
	Comment   string `json:"comment"`
	Corrected bool   `json:"corrected"`
	Name      string `json:"name"`
}

// PhaseCorrectedRemoved è la voce di storia della fase di partenza di una correzione di fase.
type PhaseCorrectedRemoved struct {
	Name string `json:"name"`
}

// PhaseCorrectedNotice è il contenuto dell'avviso a chi segue una richiesta corretta di fase.
type PhaseCorrectedNotice struct {
	Corrected bool   `json:"corrected"`
	From      string `json:"from"`
	To        string `json:"to"`
}

// PhaseCorrectedAudit è il record di registro di una correzione di fase.
type PhaseCorrectedAudit struct {
	ApprovalsClosed int    `json:"approvals_closed"`
	From            string `json:"from"`
	Key             string `json:"key"`
	Reason          string `json:"reason"`
	To              string `json:"to"`
}

type sensitiveKindsAudit struct {
	Kinds []string `json:"kinds"`
}

// FourEyesSkippedAudit è il record di registro di un cambiamento sensibile fatto d'ufficio senza la doppia firma.
type FourEyesSkippedAudit struct {
	Area          string `json:"area"`
	FourEyes      string `json:"four_eyes"`
	Key           string `json:"key"`
	Kind          string `json:"kind"`
	Reason        string `json:"reason"`
	SensitiveKind string `json:"sensitive_kind"`
}

// ProposalCreatedAudit è il record di registro di una proposta di cambiamento sensibile in attesa della seconda firma.
type ProposalCreatedAudit struct {
	Area          string   `json:"area"`
	Key           string   `json:"key"`
	Kind          string   `json:"kind"`
	SensitiveKind string   `json:"sensitive_kind"`
	Superseded    []string `json:"superseded"`
	Title         string   `json:"title"`
}

type proposalProposedNotice struct {
	By            string `json:"by"`
	Event         string `json:"event"`
	ProposalID    string `json:"proposal_id"`
	SensitiveKind string `json:"sensitive_kind"`
	Title         string `json:"title"`
}

// ProposalDecidedNotice è il contenuto dell'avviso a chi ha proposto un cambiamento, quando viene deciso.
type ProposalDecidedNotice struct {
	By            string `json:"by"`
	Event         string `json:"event"`
	Note          string `json:"note"`
	ProposalID    string `json:"proposal_id"`
	SensitiveKind string `json:"sensitive_kind"`
	Title         string `json:"title"`
}

// ConfidentialAdded è la voce di storia di chi entra nella cerchia di una richiesta riservata.
type ConfidentialAdded struct {
	Change  string   `json:"change"`
	Groups  []string `json:"groups"`
	Members []string `json:"members"`
}

// ConfidentialRemoved è la voce di storia di chi esce dalla cerchia di una richiesta riservata.
type ConfidentialRemoved struct {
	Groups  []string `json:"groups"`
	Members []string `json:"members"`
}

// ConfidentialAudit è il record di registro di una modifica della cerchia di una richiesta riservata.
type ConfidentialAudit struct {
	Change  string `json:"change"`
	Groups  int    `json:"groups"`
	Key     string `json:"key"`
	Members int    `json:"members"`
}

type reviewNeededNotice struct {
	Event string `json:"event"`
}

type byAdminNotice struct {
	Event     string `json:"event"`
	InPlaceOf string `json:"in_place_of"`
	Reason    string `json:"reason"`
}

// RuleRunRecord è la parte comune delle voci della storia e del registro di un'esecuzione di regola.
type RuleRunRecord struct {
	Event      string `json:"event"`
	Key        string `json:"key"`
	Occurrence string `json:"occurrence,omitempty"`
	ProcessID  string `json:"process_id,omitempty"`
	Rule       string `json:"rule"`
	System     bool   `json:"system,omitempty"`
	Version    int    `json:"version"`
}

// RuleActionRecord è la voce di storia di un'azione di regola eseguita.
type RuleActionRecord struct {
	RuleRunRecord
	Action string `json:"action"`
	Note   string `json:"note"`
}

// RuleRunAudit è la voce del registro di un'esecuzione automatica (la nota c'è solo se non è vuota).
type RuleRunAudit struct {
	RuleRunRecord
	Note   string `json:"note,omitempty"`
	Status string `json:"status"`
}

// RuleCommentAudit è la voce del registro di un commento scritto da una regola.
type RuleCommentAudit struct {
	RuleRunRecord
	ElementID string `json:"element_id"`
}

// RuleWebhookEnvelope è il messaggio che una regola mette nella coda dei webhook.
type RuleWebhookEnvelope struct {
	ActivityID int           `json:"activity_id"`
	ActorID    string        `json:"actor_id,omitempty"`
	Added      RuleRunRecord `json:"added"`
	At         time.Time     `json:"at"`
	ElementID  string        `json:"element_id"`
	Event      string        `json:"event"`
	WebhookID  string        `json:"webhook_id"`
}

// RuleCommentBody è il corpo strutturato del commento scritto da una regola.
type RuleCommentBody struct {
	Format   string   `json:"format"`
	Mentions []string `json:"mentions"`
	Rule     string   `json:"rule"`
}

// RuleCommentAdded è la voce di storia di un commento scritto da una regola.
type RuleCommentAdded struct {
	CommentID string `json:"comment_id"`
}

// RuleCommentNotice è il contenuto dell'avviso per un commento scritto da una regola.
type RuleCommentNotice struct {
	CommentID string `json:"comment_id"`
	Excerpt   string `json:"excerpt"`
}

// RuleNotifyNotice è il contenuto dell'avviso mandato da una regola.
type RuleNotifyNotice struct {
	Message string `json:"message"`
	Rule    string `json:"rule"`
}

// RelationTargetAdded è la voce di storia dell'elemento di partenza di un collegamento: nomina quello di arrivo.
type RelationTargetAdded struct {
	Target string `json:"target"`
}

// RelationSourceAdded è la voce di storia dell'elemento di arrivo di un collegamento: nomina quello di partenza.
type RelationSourceAdded struct {
	Source string `json:"source"`
}

// AutomationSettingsAudit è il record di registro di una modifica delle impostazioni delle regole periodiche.
type AutomationSettingsAudit struct {
	Enabled   bool `json:"enabled"`
	MaxPerRun int  `json:"max_per_run"`
	RunHour   int  `json:"run_hour"`
}
