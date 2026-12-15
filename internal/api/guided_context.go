package api

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
)

// I dati del catalogo restano nel tenant. Al modello e al portale non vengono
// passati nomi, codici, proprietari o conteggi del catalogo.
type guideMatch struct {
	App        string `json:"app"`
	Code       string `json:"code"`
	Key        string `json:"key"`
	Capability string `json:"capability"`
	Confirmed  bool   `json:"recorded"`
	Via        string `json:"via,omitempty"`
}
type guideAdvice struct {
	Scenario string       `json:"scenario,omitempty"`
	Focus    string       `json:"focus"`
	Multi    bool         `json:"multi,omitempty"`
	Clash    bool         `json:"clash"`
	Next     string       `json:"next"`
	Size     string       `json:"size,omitempty"`
	Matches  []guideMatch `json:"matches,omitempty"`
}

var guideTerms = regexp.MustCompile(`[\pL\pN]+`)
var ignoreWords = map[string]bool{"tutti": true, "tutte": true, "anche": true, "della": true, "delle": true, "dello": true, "degli": true, "nella": true, "nelle": true, "dalla": true, "dalle": true, "sulla": true, "sulle": true, "dopo": true, "prima": true, "senza": true, "essere": true, "questo": true, "questa": true, "quando": true, "vorrei": true, "gestione": true, "sistema": true, "prova": true, "viene": true, "inviare": true, "nuova": true, "nuovo": true, "avere": true, "devono": true, "possono": true, "dovrebbe": true, "abbiamo": true, "dobbiamo": true, "other": true, "which": true, "would": true, "should": true}

func guideTokens(text string) []string {
	seen := map[string]bool{}
	terms := []string{}
	for _, word := range guideTerms.FindAllString(strings.ToLower(text), -1) {
		if len(terms) >= 90 {
			break
		}
		if utf8.RuneCountInString(word) < 5 || ignoreWords[word] {
			continue
		}
		if utf8.RuneCountInString(word) >= 6 {
			word = strings.TrimRight(word, "aeio")
		}
		if len(word) < 4 || seen[word] {
			continue
		}
		seen[word] = true
		terms = append(terms, word)
	}
	return terms
}

// Una frase che esclude esplicitamente un intervento non è una candidatura.
// Conserviamo il testo originale nello storico e per la revisione umana.
// Gli impatti registrati sul Demand hanno comunque precedenza.
var guideExclusions = regexp.MustCompile(`(?i)\b(non (cambiare|modificare|toccare|coinvolgere)|escludiamo|escludere|nessuna modifica (a|su)|do not (change|modify|touch)|exclude)\b[^,;.!?\n]*`)
var guideTaxWord = regexp.MustCompile(`\b(impost[ae]|taxes|tax)\b`)

func guideScope(d *guidedDraft) string {
	return guideExclusions.ReplaceAllString(strings.ToLower(guideContent(d)), " ")
}

var guideDelimiters = regexp.MustCompile(`[^\pL\pN_-]+`)

func guideCatalog(ctx context.Context, tx pgx.Tx, text, request string) ([]guideMatch, error) {
	// Solo titoli di oggetti attivi del catalogo condiviso. I legami diretti
	// della domanda approvata prevalgono sulla somiglianza del testo.
	terms := guideTokens(text)
	rows, err := tx.Query(ctx, `with active as (
  select e.id,e.ref,e.title from elements e
  join element_types et on et.id=e.type_id and et.tenant_id=e.tenant_id and et.key in ('application','capability')
  join spaces s on s.tenant_id=e.tenant_id and s.id=e.space_id
  left join options o on o.id=e.state_id
  where e.deleted_at is null and not e.is_draft and e.confidential_root_id is null
    and coalesce(s.settings->>'access','')<>'restricted' and coalesce(o.category,'') not in ('done','cancelled')
 ), edges as (
  select r.source_id,c.title from relations r join relation_types rt on rt.id=r.type_id and rt.tenant_id=r.tenant_id and rt.ea_category='capability' and not rt.archived
  join active c on c.id=r.target_id join ext_capability ec on ec.element_id=c.id
 ), supported as (
  select distinct i.application_id from ext_impact i join elements e on e.id=i.element_id
  join spaces s on s.id=e.space_id and s.tenant_id=e.tenant_id and coalesce(s.settings->>'access','')<>'restricted'
  where i.request_id=nullif($3,'')::uuid and i.change_kind<>'none' and e.deleted_at is null and not e.is_draft and e.confidential_root_id is null
 ), scored as (
  select e.id,a.code,e.ref,e.title,coalesce(c.title,'') as cap, s.application_id is not null as recorded,
   (case when s.application_id is not null then 100 else 0 end +
    case when length(a.code)>=3 and position(' '||lower(a.code)||' ' in $2)>0 then 8 else 0 end +
    (select count(*) from unnest($1::text[]) word where lower(e.title) like '%'||word||'%')*2+
    (select count(*) from unnest($1::text[]) word where lower(c.title) like '%'||word||'%')*3) as score
  from active e join ext_application a on a.element_id=e.id
  left join edges c on c.source_id=e.id left join supported s on s.application_id=e.id
 ), best as (
  select distinct on (ref) * from scored where score>=2 order by ref,score desc,cap
 ), direct as (
  select * from best order by score desc,ref limit 8
 ), affected as (
  select case when rt.impact_direction='forward' then r.source_id else r.target_id end as consumer,
   case when rt.impact_direction='forward' then r.target_id else r.source_id end as provider
  from relations r join relation_types rt on rt.id=r.type_id and rt.tenant_id=r.tenant_id
  where rt.ea_category='dependency' and rt.impact_direction<>'none' and not rt.archived
 ), neighbours as (
  select distinct on (a.element_id) e.title,a.code,e.ref,coalesce(c.title,'') as cap,d.code as via
  from affected r join direct d on d.id=r.provider
  join active e on e.id=r.consumer join ext_application a on a.element_id=e.id
  left join edges c on c.source_id=e.id
  where not exists(select from direct dm where dm.id=e.id)
  order by a.element_id,d.score desc,d.code,c.title
 ), ranked as (
  select title,code,ref,cap,recorded,'' as via,score from direct
  union all
  select title,code,ref,cap,false,via,0 from neighbours
 )
 select title,code,ref,cap,recorded,via from ranked order by score desc,ref limit 8`, terms, " "+guideDelimiters.ReplaceAllString(strings.ToLower(text), " ")+" ", request)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[guideMatch])
}

var focusRules = []struct {
	name  string
	terms []string
}{
	{"tax", []string{"aliquot", "fiscal", "tassaz", "tax rate"}},
	{"commission", []string{"provvigion", "commissions"}},
	{"payment", []string{"pagament", "incass", "quietanz", "premi", "payment"}},
	{"claims", []string{"sinistr", "indennizz", "liquidaz", "claims"}},
	{"digital", []string{"canal", "portale", "agenzi", "sportell", "portal"}},
	{"data", []string{"consens", "anagrafic", "privacy", "recapiti", "contatt"}},
}

func guideFocus(text string) string {
	text = strings.ToLower(text)
	if guideTaxWord.MatchString(text) {
		return "tax"
	}
	for _, rule := range focusRules {
		for _, term := range rule.terms {
			if strings.Contains(text, term) {
				return rule.name
			}
		}
	}
	return ""
}

var initialFields = []string{"idea", "people", "goal", "boundary", "scope", "example", "constraint"}
var demandFields = []string{"idea", "people", "goal", "boundary", "scope", "example", "constraint", "exception", "acceptance", "handover"}

func guideFields(stage string) []string {
	if stage == "demand" {
		return demandFields
	}
	return initialFields
}
func guideContent(d *guidedDraft) string {
	var text []string
	text = append(text, d.Answers["title"], d.Answers["summary"])
	for _, k := range guideFields(d.Stage) {
		if v := d.Answers[k]; v != "" {
			text = append(text, v)
		}
	}
	return strings.Join(text, "\n")
}

func guideAnalyze(d *guidedDraft, matches []guideMatch, technical bool) guideAdvice {
	text := guideScope(d)
	result := guideAdvice{Focus: guideFocus(text), Next: "ready", Multi: len(matches) > 1}
	// Il business riceve una domanda sul comportamento osservabile. Solo chi
	// pianifica può vedere la relazione o l'impatto che la giustifica.
	if result.Multi {
		result.Scenario = "channels"
	}
	for _, m := range matches {
		if m.Confirmed {
			result.Scenario = "continuity"
		}
		if m.Via != "" {
			result.Scenario = "transfer"
			break
		}
	}
	if technical {
		result.Matches = matches
	}
	if result.Focus == "" {
		for _, m := range matches {
			if m.Via != "" {
				continue
			}
			result.Focus = guideFocus(m.Capability + " " + m.App)
			if result.Focus != "" {
				break
			}
		}
	}
	if result.Focus == "" {
		result.Focus = "general"
	}
	// Una divergenza è solo una domanda. Una decisione esplicita prevale
	// sugli esempi iniziali, che restano consultabili nello storico.
	has := func(terms ...string) bool {
		for _, s := range terms {
			if strings.Contains(text, s) {
				return true
			}
		}
		return false
	}
	channelConflict := has("solo online", "solo web", "solo app") && has("anche in agenzia", "anche allo sportello")
	result.Clash = d.Answers["boundary"] == "" && ((has("emission", "emess", "decorrenza") && has("incass", "pagament", "pagat")) || channelConflict)
	if result.Clash && channelConflict {
		result.Focus = "digital"
	}
	for _, field := range guideFields(d.Stage) {
		if strings.TrimSpace(d.Answers[field]) == "" {
			result.Next = field
			break
		}
	}
	// Il perimetro diventa la prossima domanda quando ci sono più sistemi da coordinare.
	if result.Multi && d.Answers["people"] != "" && d.Answers["goal"] != "" && d.Answers["scope"] == "" && d.Answers["boundary"] == "" {
		result.Next = "scope"
	}
	if result.Clash {
		result.Next = "boundary"
	}
	// Fasce sperimentali, indicate espressamente come tali nella vista tecnica.
	// Si evita una cifra quando manca una base minima o l'ipotesi è incompleta.
	if technical && len(matches) > 0 && result.Next == "ready" && !result.Clash && !has("non so", "da chiarire", "da decidere", "da definire", "da verificare", "tbd", "unknown", "undecided", "? da") {
		switch {
		case len(matches) > 4:
			result.Size = "large"
		case result.Multi:
			result.Size = "medium"
		default:
			result.Size = "small"
		}
	}
	return result
}
func (s *Server) guidedContext(ctx context.Context, tx pgx.Tx, a engine.Actor, d *guidedDraft, arch bool) error {
	var matches []guideMatch
	if arch {
		var err error
		matches, err = guideCatalog(ctx, tx, guideScope(d), d.RequestID)
		if err != nil {
			return err
		}
	}
	d.Advice = guideAnalyze(d, matches, a.Has("element.read") && a.Has("projects.plan"))
	return nil
}
