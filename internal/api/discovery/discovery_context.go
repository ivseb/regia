package discovery

import (
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
)

// companyFor raccoglie ciò che Regia sa sugli argomenti di una domanda: applicazioni, pagine, richieste, impostazioni,
// rilasci. materials sono i testi della Discovery da cui si ricavano gli argomenti, dopo la domanda.
func (s *Server) companyFor(tx pgx.Tx, e *discoveryEnv, h discoveryHead, question string, materials []string) (*companyContext, error) {
	texts := []string{question, h.Title + "\n" + h.Goal}
	for _, body := range materials {
		// Le trascrizioni lunghe non devono coprire gli altri testi.
		if r := []rune(body); len(r) > 18000 {
			body = string(r[:9000]) + string(r[len(r)-9000:])
		}
		texts = append(texts, body)
	}
	c := &companyContext{Topics: questionTopics(question, texts)}
	if err := s.addApplicationEvidence(tx, e, h, question, c, texts); err != nil {
		return nil, err
	}
	if err := s.addKnowledgeEvidence(tx, e, c); err != nil {
		return nil, err
	}
	return c, s.operationalEvidence(tx, e, h, c, texts)
}

// questionTopics mette prima i termini della domanda, così restano anche dopo molti testi.
func questionTopics(question string, texts []string) []string {
	focus := dsc.Topics(question)
	terms := append([]string{}, focus[:min(3, len(focus))]...)
	seen := map[string]bool{}
	for _, t := range terms {
		seen[t] = true
	}
	for _, t := range dsc.Topics(texts...) {
		if !seen[t] {
			terms = append(terms, t)
		}
	}
	return terms[:min(len(terms), 12)]
}

// addApplicationEvidence cerca nel catalogo le applicazioni citate.
func (s *Server) addApplicationEvidence(tx pgx.Tx, e *discoveryEnv, h discoveryHead, question string, c *companyContext, texts []string) error {
	if e.off["architecture"] || !e.actor.Has("element.read") {
		return nil
	}
	terms := dsc.Topics(applicationQuery(question), applicationQuery(strings.Join(texts, " ")))
	search := []rune(strings.Join(terms, " "))
	if len(search) < 2 {
		return nil
	}
	item, err := s.discoveryContext(tx, e, h, discoveryRequest{Kind: "architecture", Text: string(search[:min(4900, len(search))])})
	if err != nil {
		return err
	}
	c.Applications = item.(applicationMatches).Matches
	for _, m := range c.Applications {
		c.add("element", m.Key, m.Key+" · "+m.App, "Applicazione del catalogo: "+m.Code+" "+m.App+" · capability: "+m.Capability+" · dipendenza da: "+m.Via)
	}
	return nil
}

// addKnowledgeEvidence aggiunge le pagine della base di conoscenza che c'entrano.
func (s *Server) addKnowledgeEvidence(tx pgx.Tx, e *discoveryEnv, c *companyContext) error {
	if e.off["knowledge"] || s.Knowledge == nil || !e.actor.Has("element.read") {
		return nil
	}
	hits, err := s.Knowledge.Related(e.ctx, tx, e.actor, c.Topics)
	if err != nil {
		return err
	}
	for _, hit := range hits {
		var excerpt strings.Builder
		for _, segment := range hit.Excerpt {
			excerpt.WriteString(segment.Text)
		}
		if relevantExcerpt(hit.Title, excerpt.String(), c.Topics) {
			c.add("document", hit.Key, hit.Key+" · "+hit.Title, excerpt.String())
		}
	}
	return nil
}

var errAssistInput = engine.InvalidValue("text", "Scrivi una domanda di 2.000 caratteri al massimo.")
