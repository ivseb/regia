package knowledge

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// Template di pagina. Quelli di partenza valgono per tutti gli spazi (space_id null) e li
// modifica l'amministratore del tenant; ogni spazio può aggiungere i suoi. Nel testo
// {{titolo}}, {{data}} e {{autore}} si sostituiscono alla creazione della pagina.

// Template è un modello di pagina.
type Template struct {
	ID           string `json:"id"`
	SpaceKey     string `json:"space_key,omitempty"` // vuoto = tutti gli spazi
	Key          string `json:"key"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Body         string `json:"body"`
	Controlled   bool   `json:"controlled"`
	ReviewMonths *int   `json:"review_months"`
	Archived     bool   `json:"archived"`
	CanEdit      bool   `json:"can_edit"`
}

func months(n int) *int { return &n }

var starterTemplates = []Template{
	{Key: "runbook", Name: "Runbook", Description: "Procedura operativa di un servizio: avvio, arresto, controlli, incidenti tipici.", Body: `> [!NOTA] Servizio, responsabile e reperibilità sono all'inizio: chi apre il runbook durante un incidente deve trovarli subito.

| | |
|---|---|
| Servizio | |
| Responsabile | |
| Reperibilità | |
| Ultima verifica | {{data}} |

## Panoramica
Cosa fa il servizio, da cosa dipende e chi lo usa.

## Avvio e arresto
1.
2.

## Controlli di salute
-

## Incidenti tipici
### Sintomo
**Causa probabile:**

**Rimedio:**
` + "```" + `
comando
` + "```" + `

> [!ATTENZIONE] Indica qui le operazioni irreversibili e chi deve approvarle.

## Contatti ed escalation
-
`},
	{Key: "adr", Name: "Decisione di architettura (ADR)", Description: "Una decisione, il contesto, le alternative scartate e le conseguenze.", Body: `| | |
|---|---|
| Stato | Proposta |
| Data | {{data}} |
| Autore | {{autore}} |

## Contesto
Quale problema, quali vincoli (normativi, tecnici, di costo).

## Decisione
Cosa si fa, in una frase.

## Alternative considerate
| alternativa | pro | contro |
|---|---|---|
| | | |

## Conseguenze
-

## Collegamenti
Richieste e applicazioni interessate (es. DEM-12, APP-3).
`},
	{Key: "policy", Name: "Policy", Description: "Documento controllato con scopo, ambito, regole, ruoli ed eccezioni; approvazione e revisione annuale.", Controlled: true, ReviewMonths: months(12), Body: `> [!NOTA] Documento controllato: vale la versione approvata. Le modifiche passano da revisori e approvatori.

## Scopo

## Ambito di applicazione

## Riferimenti normativi
-

## Regole
1.

## Ruoli e responsabilità
| ruolo | responsabilità |
|---|---|
| | |

## Eccezioni
Come si chiede una deroga e chi la approva.

## Storia del documento
Le versioni, gli autori e le approvazioni sono nello storico della pagina.
`},
	{Key: "minutes", Name: "Verbale di riunione", Description: "Partecipanti, ordine del giorno, decisioni e azioni con responsabile e scadenza.", Body: `| | |
|---|---|
| Data | {{data}} |
| Redatto da | {{autore}} |
| Partecipanti | |

## Ordine del giorno
1.

## Discussione

## Decisioni
-

## Azioni
| azione | responsabile | scadenza |
|---|---|---|
| | | |
`},
	{Key: "guide", Name: "Guida", Description: "Istruzioni passo passo per chi usa un sistema o un processo.", Body: `## A chi serve

## Prima di iniziare
-

## Passi
1.
2.

> [!SUGGERIMENTO] Aggiungi le immagini trascinandole nell'editor o incollandole.

## Domande frequenti
`},
	{Key: TemplateProjectSheet, Name: "Scheda di progetto", Description: "La documentazione di un progetto in una pagina: obiettivo, perimetro, persone, piano, budget, rischi, decisioni e stato.", Body: ProjectSheetBody},
}

var templateKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Templates elenca i template disponibili nello spazio: quelli di tutti gli spazi e i suoi.
func (s *Service) Templates(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey string) ([]Template, error) {
	sp, err := s.space(ctx, tx, actor, spaceKey)
	if err != nil {
		return nil, err
	}
	// I modelli di tutti gli spazi: l'amministratore e chi è responsabile dell'area «Documenti».
	global, err := engine.CanConfigure(ctx, tx, actor, engine.AreaDocuments, "", "")
	if err != nil {
		return nil, err
	}
	rows, err := knowledgesql.New(tx).SpaceTemplates(ctx, sp.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Template, len(rows))
	for i, r := range rows {
		out[i] = templateOf(knowledgesql.TemplateByIDRow(r))
		if r.SpaceKey == "" {
			out[i].CanEdit = global
		} else {
			out[i].CanEdit = sp.Rights.Manage
		}
	}
	return out, nil
}

// templateOf compone il modello dalla riga letta; chi chiama stabilisce se l'attore può modificarlo.
func templateOf(r knowledgesql.TemplateByIDRow) Template {
	return Template{ID: r.ID, SpaceKey: r.SpaceKey, Key: r.Key, Name: r.Name, Description: r.Description, Body: r.Body, Controlled: r.Controlled,
		ReviewMonths: optInt(r.ReviewMonths), Archived: r.Archived}
}

// TemplateInput crea o modifica un template.
type TemplateInput struct {
	Key          string  `json:"key"`
	Name         *string `json:"name"`
	Description  *string `json:"description"`
	Body         *string `json:"body"`
	Controlled   *bool   `json:"controlled"`
	ReviewMonths *int    `json:"review_months"`
	Archived     *bool   `json:"archived"`
}

// CreateTemplate aggiunge un template allo spazio (chi amministra lo spazio).
func (s *Service) CreateTemplate(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey string, in TemplateInput) (*Template, error) {
	sp, err := s.space(ctx, tx, actor, spaceKey)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Manage {
		return nil, engine.ErrForbidden
	}
	return s.createTemplate(ctx, tx, actor, &sp.ID, sp.Key, in)
}

// CommonTemplates elenca i modelli comuni a tutti gli spazi (la pagina «Modelli
// comuni dei documenti» delle impostazioni). Li gestisce l'amministratore e chi è responsabile
// dell'area «Documenti», anche senza amministrare nessuno spazio.
func (s *Service) CommonTemplates(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Template, error) {
	if err := engine.RequireConfigure(ctx, tx, actor, engine.AreaDocuments, "", ""); err != nil {
		return nil, err
	}
	rows, err := knowledgesql.New(tx).CommonTemplates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Template, len(rows))
	for i, r := range rows {
		out[i] = Template{ID: r.ID, Key: r.Key, Name: r.Name, Description: r.Description, Body: r.Body, Controlled: r.Controlled,
			ReviewMonths: optInt(r.ReviewMonths), Archived: r.Archived, CanEdit: true}
	}
	return out, nil
}

// CreateCommonTemplate aggiunge un modello comune a tutti gli spazi (amministratore o
// responsabile dell'area «Documenti»).
func (s *Service) CreateCommonTemplate(ctx context.Context, tx pgx.Tx, actor engine.Actor, in TemplateInput) (*Template, error) {
	if err := engine.RequireConfigure(ctx, tx, actor, engine.AreaDocuments, "", ""); err != nil {
		return nil, err
	}
	return s.createTemplate(ctx, tx, actor, nil, "", in)
}

// createTemplate valida e inserisce il modello (spaceID nil = comune a tutti gli spazi).
func (s *Service) createTemplate(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID *string, spaceKey string, in TemplateInput) (*Template, error) {
	in.Key = strings.TrimSpace(strings.ToLower(in.Key))
	if !templateKeyRe.MatchString(in.Key) {
		return nil, engine.InvalidCode("validation.knowledge.template_key_format", "key", "chiave del template: minuscole, cifre e _, iniziando con una lettera")
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		return nil, engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	t := Template{Key: in.Key, Name: strings.TrimSpace(*in.Name), SpaceKey: spaceKey, CanEdit: true}
	if in.Description != nil {
		t.Description = strings.TrimSpace(*in.Description)
	}
	if in.Body != nil {
		b, ok := cleanBody(*in.Body)
		if !ok {
			return nil, engine.InvalidValue("body", "testo non valido o troppo lungo")
		}
		t.Body = b
	}
	if in.Controlled != nil {
		t.Controlled = *in.Controlled
	}
	if err := validMonths(in.ReviewMonths); err != nil {
		return nil, err
	}
	if in.ReviewMonths != nil && *in.ReviewMonths > 0 {
		t.ReviewMonths = in.ReviewMonths
	}
	t.ID = db.NewID()
	created, err := knowledgesql.New(tx).InsertTemplate(ctx, knowledgesql.InsertTemplateParams{ID: t.ID, SpaceID: spaceID, Key: t.Key, Name: t.Name,
		Description: t.Description, Body: t.Body, Controlled: t.Controlled, ReviewMonths: optInt32(t.ReviewMonths)})
	if err != nil {
		return nil, err
	}
	if created == 0 {
		return nil, engine.Duplicate("key", "esiste già un template %q nello spazio", t.Key)
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "kb.template.create", EntityType: "kb_template", EntityID: t.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Key     string  `json:"key"`
		Name    string  `json:"name"`
		SpaceID *string `json:"space_id,omitempty"`
	}{t.Key, t.Name, spaceID}); err != nil {
		return nil, err
	}
	return &t, nil
}

// validMonths: da 1 a 60 mesi; 0 vuol dire «nessuna revisione periodica» (si salva vuoto).
func validMonths(m *int) error {
	if m != nil && (*m < 0 || *m > 60) {
		return engine.OutOfRange("review_months", 1, 60, "la revisione periodica va da 1 a 60 mesi")
	}
	return nil
}

// UpdateTemplate modifica un template: quelli dello spazio chi lo amministra, quelli di tutti
// gli spazi l'amministratore del tenant.
func (s *Service) UpdateTemplate(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in TemplateInput) (*Template, error) {
	q := knowledgesql.New(tx)
	locked, err := q.LockTemplate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	spaceID, spaceKey := locked.SpaceID, locked.SpaceKey
	if spaceID == nil {
		if err := engine.RequireConfigure(ctx, tx, actor, engine.AreaDocuments, "", ""); err != nil {
			return nil, err
		}
	} else {
		sp, err := s.space(ctx, tx, actor, spaceKey)
		if err != nil {
			return nil, err
		}
		if !sp.Rights.Manage {
			return nil, engine.ErrForbidden
		}
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	if err := validMonths(in.ReviewMonths); err != nil {
		return nil, err
	}
	var body *string
	if in.Body != nil {
		b, ok := cleanBody(*in.Body)
		if !ok {
			return nil, engine.InvalidValue("body", "testo non valido o troppo lungo")
		}
		body = &b
	}
	var name *string
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		name = &n
	}
	if err := q.UpdateTemplate(ctx, knowledgesql.UpdateTemplateParams{ID: id, Name: name, Description: in.Description, Body: body, Controlled: in.Controlled,
		SetMonths: in.ReviewMonths != nil, ReviewMonths: optInt32(in.ReviewMonths), Archived: in.Archived}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "kb.template.update", EntityType: "kb_template", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	row, err := q.TemplateByID(ctx, id)
	t := templateOf(row)
	t.CanEdit = true
	return &t, err
}

// templateFor carica un template utilizzabile nello spazio (anche per chiave).
func templateFor(ctx context.Context, tx pgx.Tx, spaceID, ref string) (*Template, error) {
	r, err := knowledgesql.New(tx).TemplateFor(ctx, knowledgesql.TemplateForParams{SpaceID: spaceID, Ref: ref})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("template", "", "template inesistente")
	}
	return &Template{ID: r.ID, Key: r.Key, Name: r.Name, Body: r.Body, Controlled: r.Controlled, ReviewMonths: optInt(r.ReviewMonths)}, err
}

// fill sostituisce le variabili del template.
func fill(body, title, author string, now time.Time) string {
	return fillWith(body, title, author, now, nil)
}

// fillWith è fill con i valori dei segnaposto del modello «Scheda di progetto»; quelli che non
// hanno un valore restano vuoti, così la pagina scritta a mano non mostra le graffe.
func fillWith(body, title, author string, now time.Time, vars map[string]string) string {
	args := []string{"{{titolo}}", title, "{{data}}", now.Format("02/01/2006"), "{{autore}}", author}
	for _, k := range ProjectSheetVars {
		args = append(args, "{{"+k+"}}", vars[k])
	}
	return strings.NewReplacer(args...).Replace(body)
}
