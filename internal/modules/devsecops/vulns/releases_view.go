package vulns

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/contract"
)

// Viste per l'interfaccia: pannello dell'asset o dell'applicazione, panoramica del
// portafoglio, storico dei rilasci di un servizio. Letture piccole e a insiemi: poche query
// per pagina, qualunque sia il numero dei servizi.

// ChangeRef è un change con la richiesta collegata.
type ChangeRef struct {
	ID           string   `json:"id"`
	Number       string   `json:"number"`
	Aliases      []string `json:"aliases"`
	Title        string   `json:"title"`
	RequestID    *string  `json:"request_id"`
	RequestKey   *string  `json:"request_key"`
	RequestTitle *string  `json:"request_title"`
	RequestState *string  `json:"request_state"`
	LinkedBy     *string  `json:"linked_by"`
	// ElementKey: la chiave dell'elemento del change (CHG-12), se il change ne ha uno.
	ElementKey *string `json:"element_key"`
	// ElementID: l'elemento del change, per sceglierlo di nuovo nei moduli.
	ElementID *string `json:"element_id"`
}

// ReleaseView è un rilascio.
type ReleaseView struct {
	ID            string  `json:"id"`
	ServiceID     string  `json:"service_id"`
	Service       string  `json:"service"`
	ApplicationID *string `json:"application_id"`
	Application   *string `json:"application"`
	// Environment vuoto: versione pubblicata, senza un ambiente dichiarato.
	Environment  string                 `json:"environment"`
	Production   bool                   `json:"production"`
	Version      string                 `json:"version"`
	Commit       *string                `json:"commit"`
	Image        *string                `json:"image"`
	Digest       *string                `json:"digest"`
	At           time.Time              `json:"at"`
	RequestedBy  *string                `json:"requested_by"`
	ApprovedBy   *string                `json:"approved_by"`
	ApprovedAt   *time.Time             `json:"approved_at"`
	PullRequest  *string                `json:"pull_request"`
	ReleaseURL   *string                `json:"release_url"`
	Change       *ChangeRef             `json:"change"`
	ChangeNumber *string                `json:"change_number"`
	CVEsDeclared *contract.VulnSummary  `json:"cves_at_release"`
	Checks       []contract.CheckResult `json:"checks"`
	ChecksStatus string                 `json:"checks_status"`
	// ReceivedBy e ReceivedAt: chi ha inviato il rilascio a Regia (il membro del token della
	// pipeline; vuoto per i rilasci precedenti alla migrazione 0190) e quando.
	ReceivedBy *string    `json:"received_by"`
	ReceivedAt *time.Time `json:"received_at"`
	// Manual: il rilascio non viene da una pipeline, l'ha dichiarato a mano il release manager
	// (plans_manual.go): chi, quando e perché. Nullo per i rilasci della pipeline.
	Manual *ManualDecl `json:"manual,omitempty"`
	// Voided: la registrazione a mano è stata annullata (release_void.go): chi, quando e perché.
	Voided *ManualDecl `json:"voided,omitempty"`
}

// ManualDecl è la dichiarazione a mano di un rilascio: chi l'ha registrata, quando e con quale motivo.
type ManualDecl struct {
	By     *string   `json:"by"`
	At     time.Time `json:"at"`
	Reason string    `json:"reason"`
}

const releaseChangeJoin = `
	left join changes c on c.tenant_id = r.tenant_id and c.id = coalesce(r.change_id, (select rc.change_id from release_changes rc
	  join changes c2 on c2.tenant_id = rc.tenant_id and c2.id = rc.change_id where rc.release_id = r.id and c2.kind <> 'version' order by c2.created_at desc,c2.id desc limit 1)) and c.kind <> 'version'
`

const selectRelease = `
	select r.id::text, r.service_id::text, sv.name, sv.application_element_id::text, ap.title, coalesce(en.name, ''), coalesce(en.is_production, false), r.version,
	       r.commit, r.image, r.digest, r.released_at, r.requested_by, r.approved_by, r.approved_at, r.pull_request, r.release_url,
	       r.change_number, r.cves_at_release, r.checks,
	       c.id::text, c.number, c.aliases, c.title, c.request_element_id::text, re.ref, re.title, ro.name, c.request_source,
	       rcv.display_name, r.received_at, ce.ref, ce.id::text, r.manual_at, mby.display_name, coalesce(r.manual_reason, ''),
	       case when r.withdrawn_reason is not null then r.withdrawn_at end, vby.display_name, coalesce(r.withdrawn_reason, '')
	from releases r
	left join members vby on vby.tenant_id = r.tenant_id and vby.id = r.withdrawn_by
	left join members rcv on rcv.tenant_id = r.tenant_id and rcv.id = r.received_by
	left join members mby on mby.tenant_id = r.tenant_id and mby.id = r.manual_by
	join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
	left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
	left join elements ap on ap.tenant_id = sv.tenant_id and ap.id = sv.application_element_id
` + releaseChangeJoin + `
	left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
	left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
	left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id
	left join elements ce on ce.tenant_id = c.tenant_id and ce.id = c.element_id and ce.deleted_at is null`

// LoadReleases legge i rilasci che soddisfano la condizione where (testo SQL composto da chi
// chiama, con i valori in args); where può chiudersi con ordinamento e limite.
func LoadReleases(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]ReleaseView, error) {
	// SQL testuale: la condizione sui rilasci arriva dal chiamante (per servizio, per cambio, per elenco di id).
	rows, err := tx.Query(ctx, selectRelease+" where "+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ReleaseView, error) {
		var r ReleaseView
		var cves, checks []byte
		var cid, cnum, ctitle *string
		var aliases []string
		var ch ChangeRef
		var manualAt *time.Time
		var manual, voided ManualDecl
		var voidedAt *time.Time
		err := row.Scan(&r.ID, &r.ServiceID, &r.Service, &r.ApplicationID, &r.Application, &r.Environment, &r.Production, &r.Version,
			&r.Commit, &r.Image, &r.Digest, &r.At, &r.RequestedBy, &r.ApprovedBy, &r.ApprovedAt, &r.PullRequest, &r.ReleaseURL,
			&r.ChangeNumber, &cves, &checks, &cid, &cnum, &aliases, &ctitle, &ch.RequestID, &ch.RequestKey, &ch.RequestTitle, &ch.RequestState, &ch.LinkedBy,
			&r.ReceivedBy, &r.ReceivedAt, &ch.ElementKey, &ch.ElementID, &manualAt, &manual.By, &manual.Reason, &voidedAt, &voided.By, &voided.Reason)
		if err != nil {
			return r, err
		}
		if voidedAt != nil {
			voided.At = voidedAt.UTC()
			r.Voided = &voided
		}
		if manualAt != nil {
			manual.At = manualAt.UTC()
			r.Manual = &manual
		}
		if r.ReceivedAt != nil {
			t := r.ReceivedAt.UTC()
			r.ReceivedAt = &t
		}
		if cid != nil {
			ch.ID, ch.Number, ch.Aliases, ch.Title = *cid, *cnum, aliases, *ctitle
			if ch.Aliases == nil {
				ch.Aliases = []string{}
			}
			if ch.RequestKey == nil {
				ch.RequestID = nil
			}
			r.Change = &ch
		}
		if len(cves) > 0 {
			r.CVEsDeclared = &contract.VulnSummary{}
			_ = json.Unmarshal(cves, r.CVEsDeclared)
		}
		r.Checks = []contract.CheckResult{}
		_ = json.Unmarshal(checks, &r.Checks)
		r.ChecksStatus = checksStatus(r.Checks)
		return r, nil
	})
}
