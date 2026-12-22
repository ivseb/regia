package demand

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	reviewshttp "regia/internal/api/reviews"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/reviews"
	"regia/internal/modules/work"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// Procedura guidata «Coinvolgi un team».
//
//	POST /api/v1/involve/preview   cosa verrebbe scritto, senza scrivere niente
//	POST /api/v1/involve             lo scrive: tipo di valutazione, regola e nuova versione del processo
//
// Nessuna area è cablata: la procedura scrive solo configurazione che l'amministratore potrebbe
// fare a mano (tipo di valutazione con il suo questionario, regola del processo, nuova versione).
// L'anteprima esegue lo stesso codice in una transazione che poi si annulla, quindi non può
// divergere da ciò che la conferma scrive. Per chi amministra i processi (o l'organizzazione): è
// configurazione dei processi e delle valutazioni. Creare un team nuovo dentro la procedura richiede
// anche il permesso di modificare l'architettura (o tenant.admin), come dalla pagina dei team; gli
// altri scelgono un team che c'è già.
func (s *Server) involveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/involve/preview", canInvolve(s.involvePreview))
	mux.HandleFunc("POST /api/v1/involve", canInvolve(s.involveApply))
}

// canInvolve lascia passare chi amministra i processi o l'organizzazione.
func canInvolve(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	checkProcess := shared.Can(rbac.ProcessAdmin, h)
	return shared.Authed(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.Can(rbac.TenantAdmin) {
			h(w, r, p)
			return
		}
		checkProcess(w, r)
	})
}

// involveInput: quale team, dove e quando entra in gioco, cosa fa.
type involveInput struct {
	TeamID  string `json:"team_id"`  // team esistente
	NewTeam string `json:"new_team"` // oppure il nome di un team da creare
	Process string `json:"process"`  // chiave del processo (di una richiesta)
	Phase   string `json:"phase"`    // fase d'ingresso; vuoto = alla creazione
	When    string `json:"when"`     // condizione facoltativa
	Review  bool   `json:"review"`   // parere: tipo di valutazione con questionario
	Work    bool   `json:"work"`     // lavoro: impatto sul team, epic quando lo accetta
	// Mandatory: il parere è obbligatorio (default sì).
	Mandatory *bool `json:"mandatory"`
}

type involveReview struct {
	TypeKey     string `json:"type_key"`
	TypeName    string `json:"type_name"`
	TemplateKey string `json:"template_key"`
	Mandatory   bool   `json:"mandatory"`
	NoMembers   bool   `json:"no_members"` // il team non ha persone: nessuno potrà dare il parere
}

type involveRule struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Process     string `json:"process"`
	ProcessName string `json:"process_name"`
	On          string `json:"on"`
	Phase       string `json:"phase"`
	When        string `json:"when"`
}

type involveResult struct {
	Team    string         `json:"team"`
	TeamNew bool           `json:"team_new"`
	Review  *involveReview `json:"review"`
	Work    bool           `json:"work"`
	Rule    involveRule    `json:"rule"`
	// Version: la nuova versione pubblicata del processo (le richieste già avviate restano sulla loro).
	Version  int      `json:"version"`
	Warnings []string `json:"warnings"`
	Applied  bool     `json:"applied"`
}

var errInvolveDry = errors.New("anteprima")

func init() {
	i18n.Register(map[string]i18n.Msg{
		"involve.review.name":     {It: "Parere {team}", En: "{team} opinion"},
		"involve.review.section":  {It: "Parere del team {team}", En: "{team} team opinion"},
		"involve.review.accept":   {It: "La richiesta è accettabile per il team?", En: "Is the request acceptable for the team?"},
		"involve.review.notes":    {It: "Note, condizioni e prescrizioni", En: "Notes, conditions and prescriptions"},
		"involve.review.template": {It: "Questionario del parere: {team}", En: "Opinion questionnaire: {team}"},
		"involve.rule.name":       {It: "Coinvolgi il team {team}", En: "Involve the {team} team"},
		"involve.notes":           {It: "Procedura «Coinvolgi un team»: {team}", En: "\"Involve a team\" wizard: {team}"},
	})
}

var accentBase = map[rune]byte{'à': 'a', 'á': 'a', 'è': 'e', 'é': 'e', 'ì': 'i', 'í': 'i', 'ò': 'o', 'ó': 'o', 'ù': 'u', 'ú': 'u'}

// SlugOf rende un nome una chiave (minuscole, cifre e _), sempre valida come chiave.
func SlugOf(name string) string {
	var b []byte
	for _, r := range strings.ToLower(name) {
		c, ok := accentBase[r]
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			c = byte(r)
		case !ok:
			c = '_'
		}
		if c == '_' && (len(b) == 0 || b[len(b)-1] == '_') {
			continue
		}
		b = append(b, c)
	}
	out := strings.Trim(string(b), "_")
	if out == "" || out[0] < 'a' || out[0] > 'z' {
		out = "x" + out
	}
	if len(out) > 36 {
		out = strings.TrimRight(out[:36], "_")
	}
	return out
}

// FreeKey aggiunge _2, _3… finché la chiave non esiste (exists dice se è già usata).
func FreeKey(base string, exists func(string) (bool, error)) (string, error) {
	for i := 1; i < 100; i++ {
		k := base
		if i > 1 {
			k = fmt.Sprintf("%s_%d", base, i)
		}
		used, err := exists(k)
		if err != nil || !used {
			return k, err
		}
	}
	return "", engine.InvalidValue("key", "troppe chiavi simili")
}

// involvePreview mostra che cosa farebbe il coinvolgimento di un team nel processo della richiesta, senza scrivere nulla.
func (s *Server) involvePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.involveDo(w, r, p, true)
}

// involveApply coinvolge un team nel processo della richiesta, con il parere o il lavoro scelti, e restituisce l'esito.
func (s *Server) involveApply(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.involveDo(w, r, p, false)
}

func (s *Server) involveDo(w http.ResponseWriter, r *http.Request, p *auth.Principal, dry bool) {
	var in involveInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *involveResult
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		res, err := s.coinvolgi(r.Context(), tx, shared.ActorOf(r, p), in)
		if err != nil {
			return err
		}
		res.Applied = !dry
		out = res
		if dry {
			return errInvolveDry // annulla la transazione: l'anteprima non scrive
		}
		return nil
	})
	if err != nil && !(dry && errors.Is(err, errInvolveDry)) {
		(&reviewshttp.Server{State: s.State}).ReviewsError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// involveProcess legge il processo scelto e controlla che sia quello di un tipo di richiesta, senza bozza aperta e con
// una versione pubblicata; dà anche l'evento della regola (creazione o ingresso in una fase) e riempie fase e condizione nel risultato.
func (s *Server) involveProcess(ctx context.Context, tx pgx.Tx, adm engine.Actor, in involveInput, res *involveResult) (*engine.ProcessInfo, string, error) {
	pi, err := s.Engine.GetProcess(ctx, tx, adm, strings.TrimSpace(in.Process))
	if err != nil {
		return nil, "", err
	}
	if pi.TypeKey != architecture.RequestType {
		return nil, "", engine.InvalidCode("validation.involve.process_type", "process", "il processo deve essere quello di un tipo di richiesta")
	}
	if pi.Draft != nil {
		return nil, "", engine.InvalidCode("validation.involve.draft_open", "process", "il processo ha una bozza non pubblicata: pubblicala o scartala, poi riprova")
	}
	if pi.Current == nil {
		return nil, "", engine.InvalidCode("validation.involve.no_version", "process", "il processo non ha una versione pubblicata")
	}
	on := "create"
	if ph := strings.TrimSpace(in.Phase); ph != "" {
		if !slices.ContainsFunc(pi.Current.Phases, func(x engine.Phase) bool { return x.Name == ph }) {
			return nil, "", engine.InvalidParam("validation.involve.phase_unknown", "phase", "phase", ph, "la fase %q non esiste nel processo", ph)
		}
		on = "enter:" + ph
		res.Rule.Phase = ph
	}
	if c := strings.TrimSpace(in.When); c != "" {
		if _, err := engine.ParseCondition(c); err != nil {
			return nil, "", engine.InvalidCode("validation.rule.condition_invalid", "when", "condizione non valida: %v", err)
		}
		res.Rule.When = c
	}
	return pi, on, nil
}

// involveTeam sceglie il team: uno esistente oppure uno nuovo, con il suo spazio di delivery come dalla pagina dei team.
func (s *Server) involveTeam(ctx context.Context, tx pgx.Tx, actor, adm engine.Actor, in involveInput, res *involveResult) (string, string, error) {
	var teamID, teamName string
	switch {
	case strings.TrimSpace(in.TeamID) != "":
		team, err := architecture.TeamByID(ctx, tx, strings.TrimSpace(in.TeamID))
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
		}
		if err != nil {
			return "", "", err
		}
		teamID, teamName = team.ID, team.Name
	case strings.TrimSpace(in.NewTeam) != "":
		if !actor.Has(architecture.PermWrite) && !actor.Has(rbac.TenantAdmin) {
			return "", "", engine.InvalidCode("validation.involve.new_team_forbidden", "new_team", "per creare un team nuovo serve il permesso di modificare l'architettura: scegli un team che c'è già")
		}
		id, err := s.Architecture.CreateTeam(ctx, tx, adm, architecture.TeamInput{Name: in.NewTeam})
		if err != nil {
			return "", "", err
		}
		if _, err := work.EnsureTeamSpace(ctx, tx, adm, work.SpaceInput{TeamID: id}); err != nil {
			return "", "", err
		}
		teamID, teamName, res.TeamNew = id, strings.TrimSpace(in.NewTeam), true
	default:
		return "", "", engine.Required("team_id", "scegli un team o dai il nome di uno nuovo")
	}
	return teamID, teamName, nil
}

// coinvolgi esegue tutta la procedura nella transazione data.
func (s *Server) coinvolgi(ctx context.Context, tx pgx.Tx, actor engine.Actor, in involveInput) (*involveResult, error) {
	if s.Reviews == nil || s.Architecture == nil {
		return nil, engine.ErrForbidden
	}
	if !in.Review && !in.Work {
		return nil, engine.InvalidCode("validation.involve.nothing", "review", "scegli cosa fa il team: un parere, del lavoro o tutti e due")
	}
	adm := actor
	adm.Permissions = append(slices.Clone(actor.Permissions), engine.PermProcessAdmin, "element.read", "element.write")
	lang, _ := i18n.MemberLang(ctx, tx, actor.MemberID)
	res := &involveResult{Work: in.Work, Warnings: []string{}}

	pi, on, err := s.involveProcess(ctx, tx, adm, in, res)
	if err != nil {
		return nil, err
	}

	teamID, teamName, err := s.involveTeam(ctx, tx, actor, adm, in, res)
	if err != nil {
		return nil, err
	}
	res.Team = teamName
	slug := SlugOf(teamName)

	// 3. Il parere: team valutatore (stesso nome), questionario minimo e tipo di valutazione.
	var actions []engine.Action
	if in.Review {
		rv, err := s.involveReview(ctx, tx, adm, lang, teamID, teamName, slug, in.Mandatory)
		if err != nil {
			return nil, err
		}
		res.Review = rv
		actions = append(actions, engine.Action{Kind: reviews.ActionOpen, Ref: rv.TypeKey})
		if rv.NoMembers {
			res.Warnings = append(res.Warnings, "team_empty")
		}
	}
	if in.Work {
		actions = append(actions, engine.Action{Kind: architecture.ActionCreateImpact, Ref: teamName})
	}

	// 4. La regola nella bozza del processo e la nuova versione.
	raw, _ := json.Marshal(pi.Current)
	w, err := engine.DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	ruleKey, err := FreeKey("involve_"+slug, func(k string) (bool, error) {
		return slices.ContainsFunc(w.Rules, func(x engine.Rule) bool { return x.Key == k }), nil
	})
	if err != nil {
		return nil, err
	}
	rule := engine.Rule{Key: ruleKey, Name: i18n.T(lang, "involve.rule.name", i18n.P{"team": teamName}), On: on, When: res.Rule.When, Actions: actions}
	w.Rules = append(w.Rules, rule)
	notes := i18n.T(lang, "involve.notes", i18n.P{"team": teamName})
	def, _ := json.Marshal(w)
	if _, err := s.Engine.SaveDraft(ctx, tx, adm, pi.Key, def, notes); err != nil {
		return nil, err
	}
	pub, _, err := s.Engine.Publish(ctx, tx, adm, pi.Key, notes)
	if err != nil {
		return nil, err
	}
	for _, v := range pub.Versions {
		if v.Status == "published" {
			res.Version = v.Number
		}
	}
	res.Rule.Key, res.Rule.Name, res.Rule.Process, res.Rule.ProcessName, res.Rule.On = ruleKey, rule.Name, pi.Key, pi.Name, on

	payload := involvementEvent{Team: teamName, TeamID: teamID, Process: pi.Key, Rule: ruleKey, Version: res.Version, Review: in.Review, Work: in.Work}
	if res.Review != nil {
		payload.ReviewType = &res.Review.TypeKey
	}
	err = audit.AppendPayload(ctx, tx, audit.Event{Action: "involve.apply", EntityType: "process", EntityID: pi.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
	return res, err
}

// involveReview prepara il parere: il team è l'unità scelta o creata, che valuta con i suoi membri; poi il modello
// di questionario minimo e il tipo di valutazione.
func (s *Server) involveReview(ctx context.Context, tx pgx.Tx, actor engine.Actor, lang, teamID, teamName, slug string, mandatory *bool) (*involveReview, error) {
	rv := &involveReview{Mandatory: mandatory == nil || *mandatory}
	exists := func(table string) func(string) (bool, error) {
		return func(k string) (bool, error) { return reviews.KeyExists(ctx, tx, table, k) }
	}
	members, err := reviews.UnitHasMembers(ctx, tx, teamID)
	if err != nil {
		return nil, err
	}
	rv.NoMembers = !members

	// Il modello di questionario: una sola schermata, modificabile dopo come ogni altro.
	if rv.TemplateKey, err = FreeKey("parere_"+slug, exists("questionnaire_templates")); err != nil {
		return nil, err
	}
	tp := i18n.P{"team": teamName}
	def := reviews.Definition{Name: i18n.T(lang, "involve.review.template", tp), Sections: []reviews.Section{{
		Key: "parere", Title: i18n.T(lang, "involve.review.section", tp),
		Questions: []reviews.Question{
			{Key: "accettabile", Label: i18n.T(lang, "involve.review.accept"), Type: reviews.QYesNo, Required: true},
			{Key: "note", Label: i18n.T(lang, "involve.review.notes"), Type: reviews.QText, Multiline: true},
		}}}}
	raw, _ := json.Marshal(def)
	if _, err := s.Reviews.SaveTemplateDraft(ctx, tx, actor, rv.TemplateKey, raw, i18n.T(lang, "involve.notes", tp)); err != nil {
		return nil, err
	}
	if _, err := s.Reviews.PublishTemplate(ctx, tx, actor, rv.TemplateKey, ""); err != nil {
		return nil, err
	}

	if rv.TypeKey, err = FreeKey("parere_"+slug, exists("review_types")); err != nil {
		return nil, err
	}
	rv.TypeName = i18n.T(lang, "involve.review.name", tp)
	scope := "request"
	_, err = s.Reviews.CreateType(ctx, tx, actor, reviews.TypeInput{Key: rv.TypeKey, Name: &rv.TypeName, UnitID: &teamID, Scope: &scope,
		TemplateKey: &rv.TemplateKey, Mandatory: &rv.Mandatory})
	return rv, err
}
