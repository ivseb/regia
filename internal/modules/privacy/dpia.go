package privacy

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/privacy/internal/privacysql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ElRef è un elemento collegato alla DPIA: un rischio del registro rischi o un controllo GRC.
type ElRef struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state"`
	// Detail: per un controllo l'efficacia (not_assessed, effective, partial, ineffective); per un rischio il livello residuo se noto.
	Detail string `json:"detail"`
}

// ReviewRef è una valutazione «DPIA preliminare» del questionario delle valutazioni, riusata nella DPIA.
type ReviewRef struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Request  string  `json:"request"`
	Type     string  `json:"type"`
	Stage    string  `json:"stage"`
	Outcome  *string `json:"outcome"`
	Polarity *string `json:"polarity"`
}

// DPIA è la valutazione d'impatto di un trattamento (art. 35 GDPR, da verificare).
type DPIA struct {
	ID             string     `json:"id"`
	TreatmentID    string     `json:"treatment_id"`
	Treatment      string     `json:"treatment"`
	Status         string     `json:"status"` // draft | in_review | approved
	Description    string     `json:"description"`
	Necessity      string     `json:"necessity"`
	RiskAssessment string     `json:"risk_assessment"`
	DPOOpinion     string     `json:"dpo_opinion"`
	ReviewID       *string    `json:"review_id"`
	Review         *ReviewRef `json:"review"`
	SubmittedAt    *time.Time `json:"submitted_at"`
	ApprovedAt     *time.Time `json:"approved_at"`
	ApprovedBy     *string    `json:"approved_by"`
	UpdatedAt      time.Time  `json:"updated_at"`
	Risks          []ElRef    `json:"risks"`
	Controls       []ElRef    `json:"controls"`
	// Reviews: le valutazioni DPIA del questionario tra cui scegliere (se ce ne sono).
	Reviews []ReviewRef `json:"reviews"`
}

// DPIAInput è il contenuto della DPIA (si sostituisce per intero finché non è approvata).
type DPIAInput struct {
	Description    string   `json:"description"`
	Necessity      string   `json:"necessity"`
	RiskAssessment string   `json:"risk_assessment"`
	DPOOpinion     string   `json:"dpo_opinion"`
	ReviewID       string   `json:"review_id"`
	RiskIDs        []string `json:"risk_ids"`
	ControlIDs     []string `json:"control_ids"`
}

// DPIAItem è una riga dell'elenco delle DPIA.
type DPIAItem struct {
	ID          string    `json:"id"`
	TreatmentID string    `json:"treatment_id"`
	Treatment   string    `json:"treatment"`
	Status      string    `json:"status"`
	Risks       int       `json:"risks"`
	Controls    int       `json:"controls"`
	HasReview   bool      `json:"has_review"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// DPIAs elenca le DPIA (privacy.read), le più recenti per prime.
func (s *Service) DPIAs(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]DPIAItem, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := privacysql.New(tx).ListDPIAs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DPIAItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, DPIAItem{ID: r.ID, TreatmentID: r.TreatmentID, Treatment: r.Treatment, Status: r.Status, Risks: int(r.Risks),
			Controls: int(r.Controls), HasReview: r.HasReview, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

// DPIA legge la DPIA di un trattamento (privacy.read); non esiste ancora: ErrNotFound.
func (s *Service) DPIA(ctx context.Context, tx pgx.Tx, actor engine.Actor, treatmentID string) (*DPIA, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	return loadDPIA(ctx, tx, treatmentID)
}

func loadDPIA(ctx context.Context, tx pgx.Tx, treatmentID string) (*DPIA, error) {
	if !isUUID(treatmentID) {
		return nil, engine.ErrNotFound
	}
	q := privacysql.New(tx)
	row, err := q.DPIAByTreatment(ctx, treatmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d := &DPIA{ID: row.ID, TreatmentID: row.TreatmentID, Treatment: row.Treatment, Status: row.Status, Description: row.Description,
		Necessity: row.Necessity, RiskAssessment: row.RiskAssessment, DPOOpinion: row.DpoOpinion, ReviewID: row.ReviewID,
		SubmittedAt: row.SubmittedAt, ApprovedAt: row.ApprovedAt, ApprovedBy: row.ApprovedBy, UpdatedAt: row.UpdatedAt}
	if err := loadDPIALinks(ctx, q, d); err != nil {
		return nil, err
	}
	return d, nil
}

// loadDPIALinks aggiunge alla DPIA i rischi e i controlli collegati e le valutazioni del questionario.
func loadDPIALinks(ctx context.Context, q *privacysql.Queries, d *DPIA) error {
	risks, err := q.DPIARisks(ctx, d.ID)
	if err != nil {
		return err
	}
	d.Risks = make([]ElRef, 0, len(risks))
	for _, r := range risks {
		d.Risks = append(d.Risks, ElRef{ID: r.ID, Key: r.Ref, Title: r.Title, State: r.State})
	}
	controls, err := q.DPIAControls(ctx, d.ID)
	if err != nil {
		return err
	}
	d.Controls = make([]ElRef, 0, len(controls))
	for _, c := range controls {
		d.Controls = append(d.Controls, ElRef{ID: c.ID, Key: c.Ref, Title: c.Title, State: c.State, Detail: c.Detail})
	}
	// Le valutazioni «DPIA» del questionario: quella scelta e quelle tra cui scegliere.
	choices, err := q.DPIAReviewChoices(ctx)
	if err != nil {
		return err
	}
	d.Reviews = make([]ReviewRef, 0, len(choices))
	for _, c := range choices {
		d.Reviews = append(d.Reviews, ReviewRef(c))
	}
	if d.ReviewID == nil {
		return nil
	}
	for i := range d.Reviews {
		if d.Reviews[i].ID == *d.ReviewID {
			d.Review = &d.Reviews[i]
		}
	}
	if d.Review == nil {
		// Una valutazione fuori dall'elenco si mostra comunque; se non si legge, resta vuota.
		one, err := q.DPIAReviewByID(ctx, *d.ReviewID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			r := ReviewRef(one)
			d.Review = &r
		}
	}
	return nil
}

// SaveDPIA crea o sostituisce il contenuto della DPIA di un trattamento (privacy.write). Una DPIA
// approvata non si modifica: va prima riaperta.
func (s *Service) SaveDPIA(ctx context.Context, tx pgx.Tx, actor engine.Actor, treatmentID string, in DPIAInput) (*DPIA, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if _, err := loadTreatment(ctx, tx, treatmentID); err != nil {
		return nil, err
	}
	for _, c := range []struct {
		f, v string
	}{{"description", in.Description}, {"necessity", in.Necessity}, {"risk_assessment", in.RiskAssessment}, {"dpo_opinion", in.DPOOpinion}} {
		if err := checkLen(c.f, c.v, 10000); err != nil {
			return nil, err
		}
	}
	in.Description, in.Necessity = strings.TrimSpace(in.Description), strings.TrimSpace(in.Necessity)
	in.RiskAssessment, in.DPOOpinion = strings.TrimSpace(in.RiskAssessment), strings.TrimSpace(in.DPOOpinion)
	in.RiskIDs, in.ControlIDs = uniq(in.RiskIDs), uniq(in.ControlIDs)
	if len(in.RiskIDs) > 50 || len(in.ControlIDs) > 50 {
		return nil, engine.OutOfRange("risk_ids", 0, 50, "al massimo 50 collegamenti")
	}
	if err := checkElements(ctx, tx, "risk_ids", "element", in.RiskIDs, "risk"); err != nil {
		return nil, err
	}
	if err := checkElements(ctx, tx, "control_ids", "element", in.ControlIDs, "control"); err != nil {
		return nil, err
	}
	q := privacysql.New(tx)
	if in.ReviewID != "" {
		if !isUUID(in.ReviewID) {
			return nil, engine.NotFound("review_id", "element", "valutazione non trovata")
		}
		ok, err := q.ReviewExists(ctx, in.ReviewID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.NotFound("review_id", "element", "valutazione non trovata")
		}
	}
	id, err := saveDPIAContent(ctx, q, actor, treatmentID, in)
	if err != nil {
		return nil, err
	}
	if err := auditEv(ctx, tx, actor, "privacy.dpia.save", "privacy_dpia", id, dpiaSaveAudit{TreatmentID: treatmentID, Risks: len(in.RiskIDs), Controls: len(in.ControlIDs)}); err != nil {
		return nil, err
	}
	return loadDPIA(ctx, tx, treatmentID)
}

// dpiaSaveAudit e dpiaTransitionAudit sono i dati registrati nel registro degli eventi.
type dpiaSaveAudit struct {
	TreatmentID string `json:"treatment_id"`
	Risks       int    `json:"risks"`
	Controls    int    `json:"controls"`
}

type dpiaTransitionAudit struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// saveDPIAContent crea la DPIA se manca, ne sostituisce il contenuto e i collegamenti e ne restituisce l'id.
func saveDPIAContent(ctx context.Context, q *privacysql.Queries, actor engine.Actor, treatmentID string, in DPIAInput) (string, error) {
	cur, err := q.DPIAForUpdate(ctx, treatmentID)
	id := cur.ID
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		id = db.NewID()
		if err := q.CreateDPIA(ctx, privacysql.CreateDPIAParams{ID: id, TreatmentID: treatmentID, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	case cur.Status == "approved":
		return "", engine.InvalidCode("validation.privacy.dpia_approved", "status", "la DPIA è approvata: riaprila per modificarla")
	}
	if err := q.UpdateDPIAContent(ctx, privacysql.UpdateDPIAContentParams{ID: id, Description: in.Description, Necessity: in.Necessity,
		RiskAssessment: in.RiskAssessment, DpoOpinion: in.DPOOpinion, ReviewID: sqlval.OptionalString(in.ReviewID)}); err != nil {
		return "", err
	}
	if err := q.ClearDPIARisks(ctx, id); err != nil {
		return "", err
	}
	if err := q.ClearDPIAControls(ctx, id); err != nil {
		return "", err
	}
	if len(in.RiskIDs) > 0 {
		if err := q.LinkDPIARisks(ctx, privacysql.LinkDPIARisksParams{DpiaID: id, RiskIds: in.RiskIDs}); err != nil {
			return "", err
		}
	}
	if len(in.ControlIDs) > 0 {
		if err := q.LinkDPIAControls(ctx, privacysql.LinkDPIAControlsParams{DpiaID: id, ControlIds: in.ControlIDs}); err != nil {
			return "", err
		}
	}
	return id, nil
}

func uniq(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// TransitionDPIA fa avanzare la DPIA: draft → in_review (serve una descrizione e la valutazione dei rischi),
// in_review → approved (serve il parere del DPO), e indietro (in_review → draft, approved → in_review).
func (s *Service) TransitionDPIA(ctx context.Context, tx pgx.Tx, actor engine.Actor, treatmentID, to string) (*DPIA, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if !isUUID(treatmentID) {
		return nil, engine.ErrNotFound
	}
	q := privacysql.New(tx)
	cur, err := q.DPIAForTransition(ctx, treatmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, status := cur.ID, cur.Status
	switch {
	case status == "draft" && to == "in_review":
		if cur.Description == "" || cur.RiskAssessment == "" {
			return nil, engine.InvalidCode("validation.privacy.dpia_incomplete", "status", "per metterla in revisione servono la descrizione e la valutazione dei rischi")
		}
		err = q.SubmitDPIA(ctx, id)
	case status == "in_review" && to == "approved":
		if cur.DpoOpinion == "" {
			return nil, engine.InvalidCode("validation.privacy.dpia_opinion_required", "status", "per approvarla serve il parere del DPO")
		}
		err = q.ApproveDPIA(ctx, privacysql.ApproveDPIAParams{ID: id, MemberID: sqlval.OptionalString(actor.MemberID)})
	case status == "in_review" && to == "draft":
		err = q.ReturnDPIAToDraft(ctx, id)
	case status == "approved" && to == "in_review":
		err = q.ReopenDPIA(ctx, id)
	default:
		return nil, engine.InvalidCode("validation.privacy.dpia_transition", "status", "passaggio di stato non ammesso")
	}
	if err != nil {
		return nil, err
	}
	if err := auditEv(ctx, tx, actor, "privacy.dpia.transition", "privacy_dpia", id, dpiaTransitionAudit{From: status, To: to}); err != nil {
		return nil, err
	}
	return loadDPIA(ctx, tx, treatmentID)
}
