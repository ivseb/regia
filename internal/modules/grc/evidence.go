package grc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// Evidenze: elementi "evidence" dello spazio GRC con ext_evidence. Manuali (allegato, link,
// pagina Knowledge, nota), create dal responsabile del controllo o dalla compliance e
// validate da un'altra persona con grc.admin, che le firma; oppure automatiche, inviate da
// una pipeline o da un collettore (POST /api/v1/grc/evidence/automatic, RecordAutomatic),
// già valide e firmate a nome del collettore. Un'evidenza vale fino a valid_until: di
// default la durata della frequenza del controllo più frequente a cui è collegata.
// Le verifiche dei requisiti di progetto collegati a requisiti normativi valgono come
// evidenze senza essere copiate qui (coverage.go, loadEvidence).

var manualKinds = []string{"attachment", "link", "knowledge_page", "note"}

// KindNamesEvidence sono i nomi italiani dei tipi di evidenza.
var KindNamesEvidence = map[string]string{"attachment": "allegato", "link": "link", "knowledge_page": "pagina Knowledge", "note": "nota",
	"release": "rilascio", "automatic": "automatica", CollectorVerification: "verifica di un requisito di progetto"}

// EvidenceInput crea un'evidenza manuale.
type EvidenceInput struct {
	Controls   []string `json:"controls"` // chiavi dei controlli (GRC-3): l'evidenza vale per tutti
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Note       string   `json:"note"`
	URL        string   `json:"url"`
	Page       string   `json:"page"`   // chiave della pagina Knowledge (o di un altro elemento)
	Scope      string   `json:"scope"`  // tenant (default) | legal_entity | application | process
	Target     string   `json:"target"` // chiave o codice del perimetro
	ValidFrom  string   `json:"valid_from"`
	ValidUntil string   `json:"valid_until"`
}

func parseDay(field, s string) (*time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, strings.TrimSpace(s))
	if err != nil {
		return nil, engine.InvalidCode("validation.date_invalid", field, "data non valida (AAAA-MM-GG)")
	}
	return &t, nil
}

func checkURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(s) > 2000 {
		return engine.InvalidValue("url", "indirizzo non valido (http o https)")
	}
	return nil
}

// isOwnerOf dice se l'attore è responsabile di tutti i controlli indicati.
func isOwnerOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, controlIDs []string) (bool, error) {
	if actor.MemberID == "" || len(controlIDs) == 0 {
		return false, nil
	}
	n, err := grcsql.New(tx).CountOwnedControls(ctx, grcsql.CountOwnedControlsParams{ControlIds: controlIDs, OwnerID: &actor.MemberID})
	return int(n) == len(controlIDs), err
}

// CreateEvidence crea un'evidenza manuale in bozza, collegata ai controlli.
func (s *Service) CreateEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, in EvidenceInput) (*EvidenceView, error) {
	ids, err := s.manualEvidenceControls(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	pageID, err := s.checkManualContent(ctx, tx, actor, &in)
	if err != nil {
		return nil, err
	}
	sc, err := s.resolveScope(ctx, tx, in.Scope, in.Target)
	if err != nil {
		return nil, err
	}
	validFrom, until, err := s.manualValidity(in)
	if err != nil {
		return nil, err
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: EvidenceType, Title: in.Title,
		BodyText: strings.TrimSpace(in.Note)})
	if err != nil {
		return nil, err
	}
	el2, ou := scopeTargets(sc)
	if err := grcsql.New(tx).InsertManualEvidence(ctx, grcsql.InsertManualEvidenceParams{ElementID: el.ID, Kind: in.Kind,
		Url: sqlval.OptionalString(in.URL), PageID: pageID, ScopeKind: sc.Kind, TargetElementID: el2, TargetOrgUnitID: ou,
		ValidFrom: validFrom, ValidUntil: until, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := linkControls(ctx, tx, el.ID, ids); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.evidence.create", EvidenceType, el.ID, map[string]any{"key": el.Key, "kind": in.Kind,
		"controls": ids, "scope": sc.Kind}); err != nil {
		return nil, err
	}
	return s.Evidence(ctx, tx, actor, el.ID)
}

// manualEvidenceControls risolve i controlli indicati e chiede che chi non amministra ne sia responsabile.
func (s *Service) manualEvidenceControls(ctx context.Context, tx pgx.Tx, actor engine.Actor, in EvidenceInput) ([]string, error) {
	if len(in.Controls) == 0 {
		return nil, engine.Required("controls", "indica almeno un controllo")
	}
	ids := []string{}
	for _, k := range in.Controls {
		id, err := s.controlRef(ctx, tx, k)
		if err != nil {
			return nil, engine.NotFound("controls", "control", "controllo %q inesistente", k)
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if !actor.Has(PermAdmin) {
		ok, err := isOwnerOf(ctx, tx, actor, ids)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.ErrForbidden
		}
	}
	return ids, nil
}

// checkManualContent controlla tipo, indirizzo, pagina e nota di un'evidenza manuale e restituisce l'id della pagina, se c'è.
func (s *Service) checkManualContent(ctx context.Context, tx pgx.Tx, actor engine.Actor, in *EvidenceInput) (*string, error) {
	if in.Kind == "" {
		in.Kind = "note"
	}
	if !slices.Contains(manualKinds, in.Kind) {
		return nil, engine.InvalidValue("kind", "tipo non ammesso (%s)", strings.Join(manualKinds, ", "))
	}
	in.URL = strings.TrimSpace(in.URL)
	if in.Kind == "link" && in.URL == "" {
		return nil, engine.InvalidCode("validation.grc.link_needs_url", "url", "per un link serve l'indirizzo")
	}
	if in.URL != "" {
		if err := checkURL(in.URL); err != nil {
			return nil, err
		}
	}
	var pageID *string
	if in.Kind == "knowledge_page" {
		if strings.TrimSpace(in.Page) == "" {
			return nil, engine.Required("page", "indica la pagina")
		}
		pg, err := s.eng.Get(ctx, tx, actor, in.Page)
		if err != nil {
			return nil, engine.NotFound("page", "page", "pagina %q inesistente", in.Page)
		}
		pageID = &pg.ID
	}
	if len(in.Note) > 20000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	if in.Kind == "note" && strings.TrimSpace(in.Note) == "" {
		return nil, engine.Required("note", "scrivi la nota")
	}
	return pageID, nil
}

// manualValidity calcola inizio e fine di validità di un'evidenza manuale (l'inizio di default è adesso).
func (s *Service) manualValidity(in EvidenceInput) (time.Time, *time.Time, error) {
	from, err := parseDay("valid_from", in.ValidFrom)
	if err != nil {
		return time.Time{}, nil, err
	}
	until, err := parseDay("valid_until", in.ValidUntil)
	if err != nil {
		return time.Time{}, nil, err
	}
	validFrom := s.Now()
	if from != nil {
		validFrom = *from
	}
	if until != nil && !until.After(validFrom) {
		return time.Time{}, nil, engine.InvalidCode("validation.grc.valid_until_before_start", "valid_until", "la scadenza deve venire dopo l'inizio della validità")
	}
	return validFrom, until, nil
}

func scopeTargets(sc Scope) (el, ou *string) {
	switch sc.Kind {
	case "legal_entity":
		return nil, &sc.ID
	case "application", "process":
		return &sc.ID, nil
	}
	return nil, nil
}

func linkControls(ctx context.Context, tx pgx.Tx, evidenceID string, controls []string) error {
	return grcsql.New(tx).LinkControls(ctx, grcsql.LinkControlsParams{EvidenceID: evidenceID, Controls: controls})
}

// sigInput è il contenuto firmato di un'evidenza.
type sigInput struct {
	id, kind, title, body, url, page, scopeKind, target string
	attachments                                         []string
	validFrom                                           time.Time
	validUntil                                          *time.Time
	signer                                              string
	at                                                  time.Time
}

// signature è lo SHA-256 del contenuto, di chi lo firma e di quando: cambia se cambia
// qualcosa (anche un allegato tolto), quindi rende visibile ogni modifica successiva.
func (in sigInput) signature() string {
	until := ""
	if in.validUntil != nil {
		until = in.validUntil.UTC().Format(time.RFC3339Nano)
	}
	att := slices.Clone(in.attachments)
	sort.Strings(att)
	h := sha256.New()
	fmt.Fprintf(h, "regia.grc.evidence/v1\nid=%s\nkind=%s\ntitle=%s\nbody=%s\nurl=%s\npage=%s\nscope=%s:%s\nattachments=%s\nfrom=%s\nuntil=%s\nsigner=%s\nat=%s\n",
		in.id, in.kind, in.title, in.body, in.url, in.page, in.scopeKind, in.target, strings.Join(att, ","),
		in.validFrom.UTC().Format(time.RFC3339Nano), until, in.signer, in.at.UTC().Format(time.RFC3339Nano))
	return hex.EncodeToString(h.Sum(nil))
}

// loadSig legge il contenuto firmabile di un'evidenza (allegati attuali compresi).
func loadSig(ctx context.Context, tx pgx.Tx, id string) (*sigInput, *evRow, error) {
	row, err := grcsql.New(tx).LoadEvidenceSig(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	r := &evRow{id: row.ID, key: sqlval.Deref(row.Ref), title: row.Title, body: row.BodyText, kind: row.Kind, url: row.Url, page: row.Page,
		scopeKind: row.ScopeKind, target: row.Target, status: row.Status, source: row.Source, collector: row.Collector, createdBy: row.CreatedBy,
		validatedBy: row.ValidatedBy, signature: row.Signature, validFrom: row.ValidFrom, validUntil: row.ValidUntil, validatedAt: row.ValidatedAt,
		attachments: row.Attachments}
	in := &sigInput{id: r.id, kind: r.kind, title: r.title, body: r.body, url: r.url, page: r.page, scopeKind: r.scopeKind, target: r.target,
		attachments: r.attachments, validFrom: r.validFrom, validUntil: r.validUntil}
	return in, r, nil
}

type evRow struct {
	id, key, title, body, kind, url, page, scopeKind, target, status, source, collector, createdBy, validatedBy, signature string
	validFrom                                                                                                              time.Time
	validUntil, validatedAt                                                                                                *time.Time
	attachments                                                                                                            []string
}

func (r *evRow) signer() string {
	if r.source == "automatic" {
		return "collector:" + r.collector + ":" + r.validatedBy
	}
	return r.validatedBy
}

func (s *Service) evidenceID(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	el, err := s.eng.Get(ctx, tx, sysActor, ref)
	if err != nil {
		return "", err
	}
	if el.TypeKey != EvidenceType {
		return "", engine.ErrNotFound
	}
	return el.ID, nil
}

// ValidateInput è la validazione di un'evidenza.
type ValidateInput struct {
	ValidUntil string `json:"valid_until"`
	Note       string `json:"note"`
}

// Validate valida un'evidenza in bozza e la firma (grc.admin, mai chi l'ha caricata).
func (s *Service) Validate(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ValidateInput) (*EvidenceView, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	id, err := s.evidenceID(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if err := grcsql.New(tx).LockEvidence(ctx, id); err != nil {
		return nil, err
	}
	sig, r, err := loadSig(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if r.status != "draft" {
		return nil, engine.InvalidCode("validation.grc.evidence_only_draft", "status", "si valida solo un'evidenza in bozza")
	}
	if err := requireOtherValidator(ctx, tx, actor, id, r); err != nil {
		return nil, err
	}
	if r.kind == "attachment" && len(r.attachments) == 0 {
		return nil, engine.InvalidCode("validation.grc.evidence_no_attachments", "attachments", "allega almeno un file prima di validare")
	}
	until, err := parseDay("valid_until", in.ValidUntil)
	if err != nil {
		return nil, err
	}
	at := s.Now().UTC().Truncate(time.Microsecond)
	if until == nil {
		until = r.validUntil
	}
	if until == nil {
		if until, err = defaultValidUntil(ctx, tx, id, at); err != nil {
			return nil, err
		}
	}
	u := until.UTC().Truncate(time.Microsecond)
	if !u.After(at) {
		return nil, engine.InvalidCode("validation.grc.valid_until_past", "valid_until", "la scadenza è già passata")
	}
	sig.validUntil, sig.signer, sig.at = &u, actor.MemberID, at
	signature := sig.signature()
	if err := grcsql.New(tx).SignEvidence(ctx, grcsql.SignEvidenceParams{ElementID: id, ValidUntil: &u, ValidatedBy: &actor.MemberID,
		ValidatedAt: &at, Signature: &signature, StatusNote: strings.TrimSpace(in.Note)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "grc", "validated", map[string]any{"valid_until": u.Format(time.DateOnly), "signature": signature}, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.evidence.validate", EvidenceType, id, map[string]any{"signature": signature, "valid_until": u}); err != nil {
		return nil, err
	}
	return s.Evidence(ctx, tx, actor, id)
}

// requireOtherValidator impone che chi carica non validi la propria evidenza, salvo chi amministra l'organizzazione (con motivazione).
func requireOtherValidator(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, r *evRow) error {
	if r.createdBy == "" || r.createdBy != actor.MemberID {
		return nil
	}
	if !engine.ActsAsAdmin(actor) {
		return engine.Required("validated_by", "chi ha caricato l'evidenza non la può validare: serve un'altra persona")
	}
	// Chi amministra l'organizzazione valida d'ufficio anche la sua evidenza, con la motivazione
	// (engine/by_admin.go): la separazione dei compiti cede, la storia lo dice.
	return engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "evidence.validate_own", ElementID: id,
		InPlaceOf: "un'altra persona (chi carica non valida)", NeedReason: true})
}

// defaultValidUntil calcola la scadenza di default: la durata più breve tra le frequenze dei controlli collegati.
func defaultValidUntil(ctx context.Context, tx pgx.Tx, id string, at time.Time) (*time.Time, error) {
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	days := st.DefaultValidityDays
	freqs, err := grcsql.New(tx).EvidenceControlFrequencies(ctx, id)
	if err != nil {
		return nil, err
	}
	for i, f := range freqs {
		if d := validityDays(f, st); i == 0 || d < days {
			days = d
		}
	}
	t := at.AddDate(0, 0, days)
	return &t, nil
}

// SetStatus respinge un'evidenza in bozza (rejected) o revoca una valida (revoked).
func (s *Service) SetEvidenceStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, status, note string) (*EvidenceView, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	if note == "" || len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "scrivi il motivo (massimo 2000 caratteri)")
	}
	id, err := s.evidenceID(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	from := map[string]string{"rejected": "draft", "revoked": "valid"}[status]
	if from == "" {
		return nil, engine.InvalidValue("status", "stato non ammesso (rejected, revoked)")
	}
	changed, err := grcsql.New(tx).ChangeEvidenceStatus(ctx, grcsql.ChangeEvidenceStatusParams{ElementID: id, Status: status, StatusNote: note, FromStatus: from})
	if err != nil {
		return nil, err
	}
	if changed == 0 {
		return nil, engine.InvalidValue("status", "passaggio non ammesso dallo stato attuale")
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "grc", status, note, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.evidence."+status, EvidenceType, id, nil); err != nil {
		return nil, err
	}
	return s.Evidence(ctx, tx, actor, id)
}

// AutoEvidence è un'evidenza automatica: un rilascio approvato, una scansione, una revisione
// degli accessi. È il punto di aggancio del modulo DevSecOps (collettore "devsecops.release")
// e di ogni altro collettore: l'evidenza si collega ai controlli indicati e a quelli iscritti
// al collettore (ext_control.collectors). Con lo stesso collettore e riferimento esterno
// l'invio è idempotente.
type AutoEvidence struct {
	Collector   string     `json:"collector"`
	ExternalRef string     `json:"external_ref"`
	Title       string     `json:"title"`
	Summary     string     `json:"summary"`
	URL         string     `json:"url"`
	Application string     `json:"application"` // codice (API-CLI) o chiave dell'applicazione; vuoto = tutto il tenant
	Controls    []string   `json:"controls"`
	OccurredAt  *time.Time `json:"occurred_at"`
	ValidUntil  string     `json:"valid_until"`
}

// AutoResult è l'esito di un invio automatico.
type AutoResult struct {
	Key      string   `json:"key"`
	Created  bool     `json:"created"`
	Controls []string `json:"controls"`
}

// RecordAutomatic registra un'evidenza automatica (grc.collect o grc.admin).
func (s *Service) RecordAutomatic(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AutoEvidence) (*AutoResult, error) {
	if !actor.Has(PermCollect) && !actor.Has(PermAdmin) {
		return nil, engine.ErrForbidden
	}
	if !collectorRe.MatchString(in.Collector) || in.Collector == CollectorVerification {
		return nil, engine.InvalidValue("collector", "collettore non valido (es. devsecops.release)")
	}
	in.ExternalRef = strings.TrimSpace(in.ExternalRef)
	if in.ExternalRef == "" || len(in.ExternalRef) > 200 {
		return nil, engine.TooLong("external_ref", 200, "riferimento esterno obbligatorio (massimo 200 caratteri), per l'idempotenza")
	}
	if ok, err := configured(ctx, tx); err != nil || !ok {
		return nil, errors.Join(err, engine.InvalidCode("validation.grc.module_not_configured", "collector", "modulo della conformità non configurato nel tenant"))
	}
	q := grcsql.New(tx)
	existing, err := q.AutoEvidenceByExternalRef(ctx, grcsql.AutoEvidenceByExternalRefParams{Collector: &in.Collector, ExternalRef: &in.ExternalRef})
	if err == nil {
		return &AutoResult{Key: sqlval.Deref(existing), Created: false, Controls: []string{}}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	sc, ids, err := s.autoScopeAndControls(ctx, tx, q, &in)
	if err != nil {
		return nil, err
	}
	at := s.Now().UTC().Truncate(time.Microsecond)
	from := at
	if in.OccurredAt != nil {
		from = in.OccurredAt.UTC().Truncate(time.Microsecond)
	}
	until, err := parseDay("valid_until", in.ValidUntil)
	if err != nil {
		return nil, err
	}
	if until == nil {
		st, err := loadSettings(ctx, tx)
		if err != nil {
			return nil, err
		}
		t := from.AddDate(0, 0, st.DefaultValidityDays)
		until = &t
	}
	el, err := s.insertAutoEvidence(ctx, tx, actor, q, in, sc, ids, from, at, until.UTC().Truncate(time.Microsecond))
	if err != nil {
		return nil, err
	}
	keys := []string{}
	if len(ids) > 0 {
		refs, err := q.ElementRefsByIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, r := range refs {
			keys = append(keys, sqlval.Deref(r))
		}
	}
	return &AutoResult{Key: el.Key, Created: true, Controls: keys}, nil
}

// autoScopeAndControls valida l'indirizzo e la sintesi, risolve il perimetro e raccoglie i controlli indicati più quelli iscritti al collettore.
func (s *Service) autoScopeAndControls(ctx context.Context, tx pgx.Tx, q *grcsql.Queries, in *AutoEvidence) (Scope, []string, error) {
	var err error
	in.URL = strings.TrimSpace(in.URL)
	if in.URL != "" {
		if err := checkURL(in.URL); err != nil {
			return Scope{}, nil, err
		}
	}
	if len(in.Summary) > 20000 {
		return Scope{}, nil, engine.InvalidCode("validation.grc.text_too_long", "summary", "sintesi troppo lunga")
	}
	sc := tenantScope
	if strings.TrimSpace(in.Application) != "" {
		if sc, err = s.resolveScope(ctx, tx, "application", in.Application); err != nil {
			return Scope{}, nil, err
		}
	}
	ids := []string{}
	for _, k := range in.Controls {
		id, err := s.controlRef(ctx, tx, k)
		if err != nil {
			return Scope{}, nil, engine.NotFound("controls", "control", "controllo %q inesistente", k)
		}
		ids = append(ids, id)
	}
	subscribed, err := q.ControlsSubscribedToCollector(ctx, in.Collector)
	if err != nil {
		return Scope{}, nil, err
	}
	for _, id := range subscribed {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return sc, ids, nil
}

// insertAutoEvidence crea l'elemento, lo firma a nome del collettore, lo collega ai controlli e lo scrive nel registro.
func (s *Service) insertAutoEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *grcsql.Queries, in AutoEvidence, sc Scope, ids []string, from, at, u time.Time) (*engine.Element, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = in.Collector + " " + in.ExternalRef
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: EvidenceType, Title: title, BodyText: strings.TrimSpace(in.Summary)})
	if err != nil {
		return nil, err
	}
	kind := "automatic"
	if strings.HasPrefix(in.Collector, "devsecops.") {
		kind = "release"
	}
	elT, ou := scopeTargets(sc)
	target := sc.ID
	sig := sigInput{id: el.ID, kind: kind, title: el.Title, body: strings.TrimSpace(in.Summary), url: in.URL, scopeKind: sc.Kind, target: target,
		attachments: []string{}, validFrom: from, validUntil: &u, signer: "collector:" + in.Collector + ":" + actor.MemberID, at: at}
	signature := sig.signature()
	if err := q.InsertAutoEvidence(ctx, grcsql.InsertAutoEvidenceParams{ElementID: el.ID, Collector: &in.Collector, ExternalRef: &in.ExternalRef,
		Kind: kind, Url: sqlval.OptionalString(in.URL), ScopeKind: sc.Kind, TargetElementID: elT, TargetOrgUnitID: ou, ValidFrom: from,
		ValidUntil: &u, By: sqlval.OptionalString(actor.MemberID), ValidatedAt: &at, Signature: &signature}); err != nil {
		return nil, err
	}
	if err := linkControls(ctx, tx, el.ID, ids); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.evidence.automatic", EvidenceType, el.ID, map[string]any{"collector": in.Collector,
		"external_ref": in.ExternalRef, "controls": ids}); err != nil {
		return nil, err
	}
	return el, nil
}

// ---------------------------------------------------------------------
// Viste

// EvidenceView è il dettaglio di un'evidenza.
type EvidenceView struct {
	EvidenceRef
	Note string       `json:"note"`
	URL  string       `json:"url"`
	Page *ElementLink `json:"page"`
	// PageRestricted: l'evidenza è una pagina che chi guarda non può leggere; c'è, ma non si dice quale.
	PageRestricted bool            `json:"page_restricted,omitempty"`
	Source         string          `json:"source"`
	Collector      string          `json:"collector"`
	ExternalRef    string          `json:"external_ref"`
	ValidFrom      time.Time       `json:"valid_from"`
	ValidatedAt    *time.Time      `json:"validated_at"`
	Signature      string          `json:"signature"`
	SignatureOK    bool            `json:"signature_ok"`
	StatusNote     string          `json:"status_note"`
	CreatedBy      string          `json:"created_by"`
	Linked         []LinkedControl `json:"linked_controls"`
	Attachments    int             `json:"attachments"`
	Can            EvidenceCan     `json:"can"`
}

// LinkedControl è un controllo a cui l'evidenza è collegata, con il grado dichiarato.
type LinkedControl struct {
	ElementLink
	Coverage string `json:"coverage,omitempty"`
	Via      string `json:"via"`
}

// ElementLink è un elemento citato.
type ElementLink struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

// EvidenceCan sono le azioni permesse sull'evidenza.
type EvidenceCan struct {
	Validate bool `json:"validate"`
	Reject   bool `json:"reject"`
	Revoke   bool `json:"revoke"`
	// Edit: si può correggere (manuale, in bozza o scaduta; solo chi la creerebbe).
	Edit bool `json:"edit"`
}

// Evidence restituisce un'evidenza: la vede chi ha grc.read o è responsabile di un suo controllo.
func (s *Service) Evidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*EvidenceView, error) {
	id, err := s.evidenceID(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	sig, r, err := loadSig(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	q := grcsql.New(tx)
	rows, err := q.EvidenceLinkedControls(ctx, grcsql.EvidenceLinkedControlsParams{EvidenceID: id, MemberID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	linked, owner, ownAll := linkedControlsOf(rows)
	if !CanRead(actor) && !owner {
		return nil, engine.ErrForbidden
	}
	m, sc, err := s.evidenceModel(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	names, err := q.MemberDisplayNames(ctx, grcsql.MemberDisplayNamesParams{ValidatedBy: &r.validatedBy, CreatedBy: &r.createdBy})
	if err != nil {
		return nil, err
	}
	validatedBy, createdBy := names.ValidatedBy, names.CreatedBy
	ev := &evModel{ID: r.id, Key: r.key, Title: r.title, Kind: r.kind, Collector: r.collector, Status: r.status, Scope: sc.id(),
		ValidFrom: r.validFrom, ValidUntil: r.validUntil, ValidatedBy: validatedBy, ValidatedAt: r.validatedAt, Signature: r.signature}
	v := &EvidenceView{EvidenceRef: m.evRef(ev), Note: r.body, URL: r.url, Source: r.source, Collector: r.collector, ValidFrom: r.validFrom,
		ValidatedAt: r.validatedAt, Signature: r.signature, CreatedBy: createdBy, Linked: linked, Attachments: len(r.attachments),
		Can: s.evidenceCan(actor, r, owner && ownAll)}
	extra, err := q.EvidenceExtra(ctx, id)
	if err != nil {
		return nil, err
	}
	v.StatusNote, v.ExternalRef = extra.StatusNote, sqlval.Deref(extra.ExternalRef)
	if err := s.fillEvidencePage(ctx, tx, actor, q, r, v); err != nil {
		return nil, err
	}
	if r.validatedAt != nil && r.signature != "" {
		sig.validUntil, sig.at, sig.signer = r.validUntil, *r.validatedAt, r.signer()
		v.SignatureOK = sig.signature() == r.signature
	}
	return v, nil
}

// linkedControlsOf traduce i controlli collegati e dice se chi guarda è responsabile di almeno uno e di tutti.
func linkedControlsOf(rows []grcsql.EvidenceLinkedControlsRow) ([]LinkedControl, bool, bool) {
	linked := []LinkedControl{}
	owner, ownAll := false, true
	for _, l := range rows {
		linked = append(linked, LinkedControl{ElementLink: ElementLink{ID: l.ID, Key: sqlval.Deref(l.Ref), Title: l.Title}, Coverage: l.Coverage, Via: l.Via})
		if l.IsOwner != nil && *l.IsOwner {
			owner = true
		} else {
			ownAll = false
		}
	}
	return linked, owner, ownAll
}

// evidenceModel prepara il modello minimo (impostazioni e perimetro) che serve a descrivere una sola evidenza.
func (s *Service) evidenceModel(ctx context.Context, tx pgx.Tx, r *evRow) (*model, Scope, error) {
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, Scope{}, err
	}
	m := &model{now: s.Now(), settings: st, scopes: map[string]Scope{tenantScope.id(): tenantScope}}
	m.notice = m.now.AddDate(0, 0, st.ExpiryNoticeDays)
	sc := tenantScope
	if r.target != "" {
		if sc, err = s.scopeByID(ctx, tx, r.scopeKind, r.target); err != nil {
			return nil, Scope{}, err
		}
	}
	m.scopes[sc.id()] = sc
	return m, sc, nil
}

// evidenceCan dice quali azioni l'attore può fare su un'evidenza; ownsAll vale se è responsabile di tutti i suoi controlli.
func (s *Service) evidenceCan(actor engine.Actor, r *evRow, ownsAll bool) EvidenceCan {
	return EvidenceCan{Validate: actor.Has(PermAdmin) && r.status == "draft" && (r.createdBy != actor.MemberID || engine.ActsAsAdmin(actor)),
		Reject: actor.Has(PermAdmin) && r.status == "draft", Revoke: actor.Has(PermAdmin) && r.status == "valid",
		Edit: r.source == "manual" && (actor.Has(PermAdmin) || ownsAll) &&
			(r.status == "draft" || (r.status == "valid" && r.validUntil != nil && !r.validUntil.After(s.Now())))}
}

// fillEvidencePage descrive la pagina dell'evidenza, o segna che c'è ma chi guarda non la può leggere.
func (s *Service) fillEvidencePage(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *grcsql.Queries, r *evRow, v *EvidenceView) error {
	if r.page == "" {
		return nil
	}
	readable, err := s.eng.CanRead(ctx, tx, actor, r.page)
	if err != nil {
		return err
	}
	v.PageRestricted = !readable
	if readable {
		if pg, err := q.ElementLinkByID(ctx, r.page); err == nil && pg.Ref != nil {
			v.Page = &ElementLink{ID: pg.ID, Key: *pg.Ref, Title: pg.Title}
		}
	}
	return nil
}

// ignoreNoRows: un perimetro sparito lascia chiave e nome vuoti.
func ignoreNoRows(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

// scopeByID ricostruisce un perimetro dal suo id.
func (s *Service) scopeByID(ctx context.Context, tx pgx.Tx, kind, id string) (Scope, error) {
	sc := Scope{Kind: kind, ID: id}
	q := grcsql.New(tx)
	if kind == "legal_entity" {
		row, err := q.ScopeOrgUnit(ctx, id)
		sc.Key, sc.Name = row.Ref, row.Name
		return sc, ignoreNoRows(err)
	}
	row, err := q.ScopeElement(ctx, id)
	sc.Key, sc.Name = sqlval.Deref(row.Ref), row.Title
	return sc, ignoreNoRows(err)
}

// EvidenceList elenca le evidenze (anche le verifiche dei requisiti di progetto), con filtro
// sullo stato: valid, expiring, expired, draft, rejected, revoked (vuoto = tutte).
func (s *Service) EvidenceList(ctx context.Context, tx pgx.Tx, actor engine.Actor, status string) ([]EvidenceRef, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	m, err := s.loadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	byID := map[string]*EvidenceRef{}
	order := []string{}
	for _, c := range m.ctrlOrder {
		for _, ev := range c.evidence {
			er := byID[ev.ID]
			if er == nil {
				ref := m.evRef(ev)
				er = &ref
				byID[ev.ID] = er
				order = append(order, ev.ID)
			}
			if !containsStr(er.Controls, c.Key) {
				er.Controls = append(er.Controls, c.Key)
			}
		}
	}
	out := []EvidenceRef{}
	for _, id := range order {
		if er := byID[id]; status == "" || er.Status == status {
			out = append(out, *er)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].ValidUntil, out[j].ValidUntil
		if a == nil || b == nil {
			return b == nil && a != nil
		}
		return a.Before(*b)
	})
	return out, nil
}
