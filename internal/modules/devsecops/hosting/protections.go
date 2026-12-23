package hosting

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/hostingsql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// Tipi e modi di una protezione. In «watch» registra e basta: non ferma niente.
var (
	ProtectionKinds = []string{"waf", "firewall", "access"}
	ProtectionModes = []string{"block", "watch"}
)

const defaultVerifyDays = 180

// ProtectionInput descrive una protezione e che cosa le sta dietro.
type ProtectionInput struct {
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Mode          string   `json:"mode"`
	TeamID        string   `json:"team_id"`
	Note          string   `json:"note"`
	VerifyDays    int      `json:"verify_days"` // ogni quanti giorni va provata
	Platforms     []string `json:"platforms"`   // tutto ciò che ci gira
	Installations []string `json:"installations"`
}

// Block è un problema che la protezione ferma, secondo la sicurezza.
type Block struct {
	CVE  string    `json:"cve"`
	Note string    `json:"note"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

// Chosen è un'installazione scelta da sola, con ciò che serve a riconoscerla.
type Chosen struct {
	ID          string `json:"id"`
	Application string `json:"application"`
	Service     string `json:"service"`
	Environment string `json:"environment"`
	URL         string `json:"url"`
}

// Protection è una protezione con il suo stato di oggi.
type Protection struct {
	ID string `json:"id"`
	ProtectionInput
	Team string `json:"team"`
	// Works: blocca, ed è stata provata di recente. State dice perché no: watching, never, expired.
	Works bool   `json:"works"`
	State string `json:"state"`
	// Soon: vale ancora, ma la prova sta per scadere.
	Soon         bool    `json:"soon"`
	VerifiedAt   string  `json:"verified_at"`
	VerifiedBy   string  `json:"verified_by"`
	VerifiedNote string  `json:"verified_note"`
	ValidUntil   string  `json:"valid_until"`
	Applications int     `json:"applications"`
	Blocks       []Block `json:"blocks"`
	// Chosen: le installazioni scelte una per una che chi guarda può vedere.
	Chosen []Chosen `json:"chosen"`
}

// ProtectionList è l'elenco delle protezioni.
type ProtectionList struct {
	Items     []Protection `json:"items"`
	CanManage bool         `json:"can_manage"`
}

// Protections elenca le protezioni in uso.
func (s *Service) Protections(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*ProtectionList, error) {
	if !readsProtections(actor) {
		return nil, engine.ErrForbidden
	}
	pol, err := vulns.LoadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	q := hostingsql.New(tx)
	rows, err := q.Protections(ctx, int32(pol.ExceptionNoticeDays))
	if err != nil {
		return nil, err
	}
	blocks, err := q.ProtectionBlocks(ctx)
	if err != nil {
		return nil, err
	}
	chosen, err := q.ProtectionChosen(ctx)
	if err != nil {
		return nil, err
	}
	out := &ProtectionList{Items: make([]Protection, len(rows)), CanManage: secures(actor)}
	at := map[string]int{}
	for i, r := range rows {
		at[r.ID] = i
		p := Protection{ID: r.ID, Team: r.Team, Works: r.Works, Soon: r.Works && r.Ending, VerifiedAt: dayText(r.VerifiedAt), VerifiedBy: r.VerifiedBy, VerifiedNote: r.VerifiedNote,
			Applications: int(r.Applications), Blocks: []Block{}, Chosen: []Chosen{},
			ProtectionInput: ProtectionInput{Name: r.Name, Kind: r.Kind, Mode: r.Mode, TeamID: r.TeamID, Note: r.Note, VerifyDays: int(r.VerifyDays),
				Platforms: r.Platforms, Installations: r.Installations}}
		if r.VerifiedAt != nil {
			p.ValidUntil = r.VerifiedAt.AddDate(0, 0, p.VerifyDays).Format(time.DateOnly)
		}
		p.State = state(r)
		out.Items[i] = p
	}
	for _, b := range blocks {
		if i, ok := at[b.ProtectionID]; ok {
			out.Items[i].Blocks = append(out.Items[i].Blocks, Block{CVE: b.Cve, Note: b.Note, By: b.DeclaredBy, At: b.DeclaredAt.Time})
		}
	}
	for _, c := range chosen {
		if i, ok := at[c.ProtectionID]; ok {
			out.Items[i].Chosen = append(out.Items[i].Chosen, Chosen{ID: c.ID, Application: c.Application, Service: c.Service, Environment: c.Environment, URL: c.Url})
		}
	}
	return out, nil
}

func state(r hostingsql.ProtectionsRow) string {
	switch {
	case r.Works:
		return ""
	case r.Mode != "block":
		return "watching"
	case r.VerifiedAt == nil:
		return "never"
	}
	return "expired"
}

// SaveProtection crea una protezione (id vuoto) o la cambia. Le scadenze che ne dipendono si ricalcolano subito.
func (s *Service) SaveProtection(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ProtectionInput) (string, error) {
	if !secures(actor) {
		return "", engine.ErrForbidden
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return "", err
	}
	in.Mode, in.VerifyDays = cmp.Or(in.Mode, "watch"), cmp.Or(in.VerifyDays, defaultVerifyDays)
	if err := cmp.Or(oneOf("kind", in.Kind, ProtectionKinds), oneOf("mode", in.Mode, ProtectionModes)); err != nil {
		return "", err
	}
	if in.VerifyDays < 1 || in.VerifyDays > 730 {
		return "", engine.InvalidValue("verify_days", "da 1 a 730 giorni")
	}
	owner, err := team(ctx, tx, in.TeamID)
	if err != nil {
		return "", err
	}
	q := hostingsql.New(tx)
	action, note, days := "devsecops.protection.update", core.Clip(in.Note, 2000), int32(in.VerifyDays)
	if id == "" {
		action = "devsecops.protection.create"
		id, err = q.ProtectionInsert(ctx, hostingsql.ProtectionInsertParams{Name: name, Kind: in.Kind, Mode: in.Mode, TeamID: owner, Note: note, VerifyDays: days})
	} else {
		err = one(q.ProtectionUpdate(ctx, hostingsql.ProtectionUpdateParams{ID: id, Name: name, Kind: in.Kind, Mode: in.Mode, TeamID: owner, Note: note, VerifyDays: days}))
	}
	if err != nil {
		return "", duplicate(err, "c'è già una protezione con questo nome")
	}
	if err := q.ProtectionTargetsClear(ctx, id); err != nil {
		return "", err
	}
	if err := q.ProtectionTargetsAdd(ctx, hostingsql.ProtectionTargetsAddParams{ID: id, Platforms: in.Platforms, Installations: in.Installations}); err != nil {
		return "", err
	}
	return id, s.protectionChanged(ctx, tx, actor, action, id, protectionAudit{Name: name, Kind: in.Kind, Mode: in.Mode, VerifyDays: in.VerifyDays,
		Platforms: in.Platforms, Installations: in.Installations})
}

// protectionChanged registra la modifica e ricalcola le scadenze: ciò che una protezione ferma non accorcia più i giorni.
func (s *Service) protectionChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, id string, payload any) error {
	if err := core.AuditDeployPayload(ctx, tx, actor, action, "protection", id, payload); err != nil {
		return err
	}
	return s.recompute(ctx, tx)
}

func (s *Service) recompute(ctx context.Context, tx pgx.Tx) error {
	pol, err := vulns.LoadVulnPolicy(ctx, tx)
	if err != nil {
		return err
	}
	_, err = s.RecomputeDue(ctx, tx, pol, "")
	return err
}

// ArchiveProtection toglie una protezione. Quali problemi fermava resta scritto: serve a sapere quali rischi accettati
// contavano su di lei.
func (s *Service) ArchiveProtection(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if !secures(actor) {
		return engine.ErrForbidden
	}
	if err := one(hostingsql.New(tx).ProtectionArchive(ctx, id)); err != nil {
		return err
	}
	return s.protectionChanged(ctx, tx, actor, "devsecops.protection.archive", id, nil)
}

// VerifyInput dice che la protezione è stata provata. At vuoto: oggi.
type VerifyInput struct {
	At   string `json:"at"`
	Note string `json:"note"`
}

// VerifyProtection registra una prova: da quel giorno la protezione vale per verify_days giorni.
func (s *Service) VerifyProtection(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in VerifyInput) error {
	if !secures(actor) {
		return engine.ErrForbidden
	}
	note := core.Clip(in.Note, 2000)
	if note == "" {
		return engine.Required("note", "scrivi come è stata provata: senza, fra sei mesi nessuno saprà quanto fidarsi")
	}
	at, err := day("at", in.At)
	if err != nil {
		return err
	}
	today := s.Today()
	if at == nil {
		at = &today
	}
	if at.After(today) {
		return engine.InvalidValue("at", "la data è nel futuro")
	}
	if err := one(hostingsql.New(tx).ProtectionVerify(ctx, hostingsql.ProtectionVerifyParams{ID: id, VerifiedAt: *at, MemberID: sqlval.OptionalString(actor.MemberID), Note: note})); err != nil {
		return err
	}
	return s.protectionChanged(ctx, tx, actor, "devsecops.protection.verify", id, protectionAudit{At: dayText(at), Note: note})
}

// BlockInput dice se una protezione ferma un problema (Stops) o non più.
type BlockInput struct {
	CVE   string `json:"cve"`
	Stops bool   `json:"stops"`
	Note  string `json:"note"`
}

// SetBlock registra che una protezione ferma un problema, per tutte le applicazioni che le stanno dietro.
func (s *Service) SetBlock(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in BlockInput) error {
	if !secures(actor) {
		return engine.ErrForbidden
	}
	cve := core.Clip(in.CVE, 200)
	if strings.HasPrefix(strings.ToLower(cve), "cve-") {
		cve = strings.ToUpper(cve)
	}
	if cve == "" {
		return engine.Required("cve", "serve il problema")
	}
	q := hostingsql.New(tx)
	if known, err := q.ProtectionKnown(ctx, id); err != nil || !known {
		return cmp.Or(err, engine.ErrNotFound)
	}
	if !in.Stops {
		if err := one(q.ProtectionUnblock(ctx, hostingsql.ProtectionUnblockParams{ID: id, Cve: cve})); err != nil {
			return err
		}
		return s.protectionChanged(ctx, tx, actor, "devsecops.protection.unblock", id, protectionAudit{CVE: cve})
	}
	note := core.Clip(in.Note, 2000)
	if note == "" {
		return engine.Required("note", "scrivi come lo sai: la regola attiva, o la prova fatta")
	}
	if err := q.ProtectionBlock(ctx, hostingsql.ProtectionBlockParams{ID: id, Cve: cve, Note: note, MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	return s.protectionChanged(ctx, tx, actor, "devsecops.protection.block", id, protectionAudit{CVE: cve, Note: note})
}
