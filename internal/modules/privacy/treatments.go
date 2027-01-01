package privacy

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/privacy/internal/privacysql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// AppRef è un'applicazione del catalogo con ciò che dichiara sui dati (campo «Dati»).
type AppRef struct {
	ID             string `json:"id"`
	Key            string `json:"key"`
	Name           string `json:"name"`
	Classification string `json:"classification"`
	Personal       bool   `json:"personal"`
	Credentials    bool   `json:"credentials"`
	Financial      bool   `json:"financial"`
}

// DPIAStub è lo stato della DPIA di un trattamento, per l'elenco.
type DPIAStub struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// Treatment è una riga del registro dei trattamenti (art. 30 GDPR, da verificare).
type Treatment struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Purpose           string    `json:"purpose"`
	LegalBasis        string    `json:"legal_basis"`
	LegalBasisNote    string    `json:"legal_basis_note"`
	DataSubjects      []string  `json:"data_subjects"`
	DataCategories    []string  `json:"data_categories"`
	SpecialCategories bool      `json:"special_categories"`
	LargeScale        bool      `json:"large_scale"`
	Profiling         bool      `json:"profiling"`
	HighRisk          bool      `json:"high_risk"`
	Recipients        string    `json:"recipients"`
	TransfersExtraEU  bool      `json:"transfers_extra_eu"`
	TransferDetails   string    `json:"transfer_details"`
	Retention         string    `json:"retention"`
	OwnerID           *string   `json:"owner_id"`
	Owner             *string   `json:"owner"`
	Status            string    `json:"status"`
	UpdatedAt         time.Time `json:"updated_at"`
	Applications      []AppRef  `json:"applications"`
	// DPIARequired: almeno un criterio dell'art. 35 (categorie particolari, larga scala, profilazione) o il giudizio del DPO.
	DPIARequired bool      `json:"dpia_required"`
	DPIA         *DPIAStub `json:"dpia"`
	// Incidents: le violazioni che citano il trattamento.
	Incidents int `json:"incidents"`
	// Issues: no_basis, no_purpose, no_application, dpia_missing.
	Issues []string `json:"issues"`
}

// TreatmentInput è il trattamento da creare o da sostituire per intero.
type TreatmentInput struct {
	Name              string   `json:"name"`
	Purpose           string   `json:"purpose"`
	LegalBasis        string   `json:"legal_basis"`
	LegalBasisNote    string   `json:"legal_basis_note"`
	DataSubjects      []string `json:"data_subjects"`
	DataCategories    []string `json:"data_categories"`
	SpecialCategories bool     `json:"special_categories"`
	LargeScale        bool     `json:"large_scale"`
	Profiling         bool     `json:"profiling"`
	HighRisk          bool     `json:"high_risk"`
	Recipients        string   `json:"recipients"`
	TransfersExtraEU  bool     `json:"transfers_extra_eu"`
	TransferDetails   string   `json:"transfer_details"`
	Retention         string   `json:"retention"`
	OwnerID           string   `json:"owner_id"`
	Status            string   `json:"status"`
	Applications      []string `json:"applications"`
}

// treatmentOf converte la riga del registro; le segnalazioni e le applicazioni le aggiunge fill.
func treatmentOf(r privacysql.ListTreatmentsRow) Treatment {
	t := Treatment{ID: r.ID, Name: r.Name, Purpose: r.Purpose, LegalBasis: r.LegalBasis, LegalBasisNote: r.LegalBasisNote,
		DataSubjects: r.DataSubjects, DataCategories: r.DataCategories, SpecialCategories: r.SpecialCategories, LargeScale: r.LargeScale,
		Profiling: r.Profiling, HighRisk: r.HighRisk, Recipients: r.Recipients, TransfersExtraEU: r.TransfersExtraEu, TransferDetails: r.TransferDetails,
		Retention: r.Retention, OwnerID: r.OwnerID, Owner: r.Owner, Status: r.Status, UpdatedAt: r.UpdatedAt, Applications: []AppRef{}, Incidents: int(r.Incidents)}
	if r.DpiaID != nil {
		t.DPIA = &DPIAStub{ID: *r.DpiaID, Status: *r.DpiaStatus}
	}
	t.DPIARequired = t.SpecialCategories || t.LargeScale || t.Profiling || t.HighRisk
	return t
}

func listTreatments(ctx context.Context, tx pgx.Tx, id *string, archived bool) ([]Treatment, error) {
	rows, err := privacysql.New(tx).ListTreatments(ctx, privacysql.ListTreatmentsParams{ID: id, Archived: archived})
	if err != nil {
		return nil, err
	}
	out := make([]Treatment, 0, len(rows))
	for _, r := range rows {
		out = append(out, treatmentOf(r))
	}
	return out, nil
}

// fill aggiunge le applicazioni e le segnalazioni a una lista di trattamenti (una sola query per le applicazioni).
func fill(ctx context.Context, tx pgx.Tx, list []Treatment) error {
	if len(list) == 0 {
		return nil
	}
	idx := map[string]int{}
	ids := make([]string, len(list))
	for i, t := range list {
		idx[t.ID], ids[i] = i, t.ID
	}
	rows, err := privacysql.New(tx).TreatmentApplications(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		a := AppRef{ID: r.ID, Key: r.Ref, Name: r.Title, Classification: r.Classification}
		a.Personal, a.Credentials, a.Financial = dataKinds(a.Classification)
		list[idx[r.TreatmentID]].Applications = append(list[idx[r.TreatmentID]].Applications, a)
	}
	for i := range list {
		t := &list[i]
		t.Issues = []string{}
		if t.LegalBasis == "" {
			t.Issues = append(t.Issues, "no_basis")
		}
		if strings.TrimSpace(t.Purpose) == "" {
			t.Issues = append(t.Issues, "no_purpose")
		}
		if len(t.Applications) == 0 {
			t.Issues = append(t.Issues, "no_application")
		}
		if t.DPIARequired && t.DPIA == nil {
			t.Issues = append(t.Issues, "dpia_missing")
		}
	}
	return nil
}

// Treatments elenca il registro (privacy.read); archived = comprende anche i trattamenti archiviati.
func (s *Service) Treatments(ctx context.Context, tx pgx.Tx, actor engine.Actor, archived bool) ([]Treatment, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	list, err := listTreatments(ctx, tx, nil, archived)
	if err != nil {
		return nil, err
	}
	return list, fill(ctx, tx, list)
}

// Treatment legge un trattamento.
func (s *Service) Treatment(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Treatment, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	return loadTreatment(ctx, tx, id)
}

func loadTreatment(ctx context.Context, tx pgx.Tx, id string) (*Treatment, error) {
	if !isUUID(id) {
		return nil, engine.ErrNotFound
	}
	list, err := listTreatments(ctx, tx, &id, true)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	if err := fill(ctx, tx, list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

// validate controlla e normalizza l'input; verifica che persona e applicazioni esistano.
func (in *TreatmentInput) validate(ctx context.Context, tx pgx.Tx) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return engine.InvalidCode("validation.privacy.name_required", "name", "serve un nome per il trattamento")
	}
	if utf8.RuneCountInString(in.Name) > 120 {
		return engine.TooLong("name", 120, "nome troppo lungo (massimo 120 caratteri)")
	}
	in.Purpose = strings.TrimSpace(in.Purpose)
	in.LegalBasisNote = strings.TrimSpace(in.LegalBasisNote)
	in.Recipients = strings.TrimSpace(in.Recipients)
	in.TransferDetails = strings.TrimSpace(in.TransferDetails)
	in.Retention = strings.TrimSpace(in.Retention)
	for _, c := range []struct {
		f, v string
		max  int
	}{{"purpose", in.Purpose, 4000}, {"legal_basis_note", in.LegalBasisNote, 2000}, {"recipients", in.Recipients, 2000},
		{"transfer_details", in.TransferDetails, 2000}, {"retention", in.Retention, 1000}} {
		if err := checkLen(c.f, c.v, c.max); err != nil {
			return err
		}
	}
	if in.LegalBasis != "" && legalBasisName(in.LegalBasis) == "" {
		return engine.InvalidValue("legal_basis", "base giuridica non riconosciuta")
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "archived" {
		return engine.InvalidValue("status", "stato non ammesso")
	}
	var err error
	if in.DataSubjects, err = cleanList("data_subjects", in.DataSubjects, 30, 80); err != nil {
		return err
	}
	if in.DataCategories, err = cleanList("data_categories", in.DataCategories, 40, 80); err != nil {
		return err
	}
	if in.OwnerID != "" {
		if !isUUID(in.OwnerID) {
			return engine.NotFound("owner_id", "member", "persona non trovata")
		}
		ok, err := privacysql.New(tx).MemberExists(ctx, in.OwnerID)
		if err != nil {
			return err
		}
		if !ok {
			return engine.NotFound("owner_id", "member", "persona non trovata")
		}
	}
	in.Applications = slices.Compact(slices.Sorted(slices.Values(in.Applications)))
	if len(in.Applications) > 100 {
		return engine.OutOfRange("applications", 0, 100, "al massimo 100 applicazioni")
	}
	return checkElements(ctx, tx, "applications", "application", in.Applications, "application")
}

// checkElements verifica che tutti gli id siano elementi (non cancellati) del tipo indicato.
func checkElements(ctx context.Context, tx pgx.Tx, field, what string, ids []string, typeKey string) error {
	if len(ids) == 0 {
		return nil
	}
	for _, id := range ids {
		if !isUUID(id) {
			return engine.NotFound(field, what, "elemento non trovato")
		}
	}
	n, err := privacysql.New(tx).CountElementsOfType(ctx, privacysql.CountElementsOfTypeParams{Ids: ids, TypeKey: typeKey})
	if err != nil {
		return err
	}
	if n != int64(len(ids)) {
		return engine.NotFound(field, what, "uno degli elementi indicati non esiste")
	}
	return nil
}

func setApps(ctx context.Context, tx pgx.Tx, id string, apps []string) error {
	q := privacysql.New(tx)
	if err := q.ClearTreatmentApps(ctx, id); err != nil {
		return err
	}
	if len(apps) == 0 {
		return nil
	}
	return q.LinkTreatmentApps(ctx, privacysql.LinkTreatmentAppsParams{TreatmentID: id, Applications: apps})
}

func isDuplicate(err error) bool {
	var ve interface{ SQLState() string }
	return errors.As(err, &ve) && ve.SQLState() == "23505"
}

// CreateTreatment aggiunge un trattamento al registro (privacy.write).
func (s *Service) CreateTreatment(ctx context.Context, tx pgx.Tx, actor engine.Actor, in TreatmentInput) (*Treatment, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if err := in.validate(ctx, tx); err != nil {
		return nil, err
	}
	id := db.NewID()
	err := privacysql.New(tx).CreateTreatment(ctx, privacysql.CreateTreatmentParams{ID: id, Name: in.Name, Purpose: in.Purpose,
		LegalBasis: sqlval.OptionalString(in.LegalBasis), LegalBasisNote: in.LegalBasisNote, DataSubjects: in.DataSubjects, DataCategories: in.DataCategories,
		SpecialCategories: in.SpecialCategories, LargeScale: in.LargeScale, Profiling: in.Profiling, HighRisk: in.HighRisk, Recipients: in.Recipients,
		TransfersExtraEu: in.TransfersExtraEU, TransferDetails: in.TransferDetails, Retention: in.Retention, OwnerID: sqlval.OptionalString(in.OwnerID),
		Status: in.Status, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	if isDuplicate(err) {
		return nil, engine.Duplicate("name", "esiste già un trattamento con questo nome")
	}
	if err != nil {
		return nil, err
	}
	if err := setApps(ctx, tx, id, in.Applications); err != nil {
		return nil, err
	}
	if err := auditEv(ctx, tx, actor, "privacy.treatment.create", "privacy_treatment", id, treatmentAudit{Name: in.Name}); err != nil {
		return nil, err
	}
	return loadTreatment(ctx, tx, id)
}

// UpdateTreatment sostituisce un trattamento (privacy.write).
func (s *Service) UpdateTreatment(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in TreatmentInput) (*Treatment, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if _, err := loadTreatment(ctx, tx, id); err != nil {
		return nil, err
	}
	if err := in.validate(ctx, tx); err != nil {
		return nil, err
	}
	err := privacysql.New(tx).UpdateTreatment(ctx, privacysql.UpdateTreatmentParams{ID: id, Name: in.Name, Purpose: in.Purpose,
		LegalBasis: sqlval.OptionalString(in.LegalBasis), LegalBasisNote: in.LegalBasisNote, DataSubjects: in.DataSubjects, DataCategories: in.DataCategories,
		SpecialCategories: in.SpecialCategories, LargeScale: in.LargeScale, Profiling: in.Profiling, HighRisk: in.HighRisk, Recipients: in.Recipients,
		TransfersExtraEu: in.TransfersExtraEU, TransferDetails: in.TransferDetails, Retention: in.Retention, OwnerID: sqlval.OptionalString(in.OwnerID),
		Status: in.Status})
	if isDuplicate(err) {
		return nil, engine.Duplicate("name", "esiste già un trattamento con questo nome")
	}
	if err != nil {
		return nil, err
	}
	if err := setApps(ctx, tx, id, in.Applications); err != nil {
		return nil, err
	}
	if err := auditEv(ctx, tx, actor, "privacy.treatment.update", "privacy_treatment", id, treatmentAudit{Name: in.Name}); err != nil {
		return nil, err
	}
	return loadTreatment(ctx, tx, id)
}

// DeleteTreatment elimina un trattamento con la sua DPIA (privacy.write).
func (s *Service) DeleteTreatment(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	if !isUUID(id) {
		return engine.ErrNotFound
	}
	name, err := privacysql.New(tx).DeleteTreatment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	return auditEv(ctx, tx, actor, "privacy.treatment.delete", "privacy_treatment", id, treatmentAudit{Name: name})
}

// treatmentAudit è il dato registrato alla creazione, alla modifica e all'eliminazione di un trattamento.
type treatmentAudit struct {
	Name string `json:"name"`
}

var dpiaStatusIt = map[string]string{"draft": "bozza", "in_review": "in revisione", "approved": "approvata"}

// WriteCSV scrive il registro dei trattamenti (art. 30) in CSV con punto e virgola, per il Garante o per l'audit.
func (s *Service) WriteCSV(ctx context.Context, tx pgx.Tx, actor engine.Actor, w io.Writer) error {
	list, err := s.Treatments(ctx, tx, actor, false)
	if err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write([]string{"nome", "finalita", "base_giuridica", "note_base_giuridica", "categorie_di_interessati", "categorie_di_dati",
		"dati_particolari", "destinatari", "trasferimenti_extra_ue", "dettaglio_trasferimenti", "conservazione", "applicazioni",
		"responsabile", "dpia_necessaria", "dpia"})
	yes := func(b bool) string {
		if b {
			return "sì"
		}
		return "no"
	}
	for _, t := range list {
		apps := make([]string, len(t.Applications))
		for i, a := range t.Applications {
			apps[i] = a.Name
		}
		dpia := ""
		if t.DPIA != nil {
			dpia = dpiaStatusIt[t.DPIA.Status]
		}
		owner := ""
		if t.Owner != nil {
			owner = *t.Owner
		}
		_ = cw.Write([]string{csvSafe(t.Name), csvSafe(t.Purpose), legalBasisName(t.LegalBasis), csvSafe(t.LegalBasisNote),
			csvSafe(strings.Join(t.DataSubjects, ", ")), csvSafe(strings.Join(t.DataCategories, ", ")), yes(t.SpecialCategories),
			csvSafe(t.Recipients), yes(t.TransfersExtraEU), csvSafe(t.TransferDetails), csvSafe(t.Retention), csvSafe(strings.Join(apps, ", ")),
			csvSafe(owner), yes(t.DPIARequired), dpia})
	}
	cw.Flush()
	return cw.Error()
}

// csvSafe neutralizza le formule dei fogli di calcolo (=, +, -, @ in testa).
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
