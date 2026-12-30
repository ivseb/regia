package discovery

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Task è un'attività proposta dentro un candidato: titolo, applicazione toccata,
// date ISO (AAAA-MM-GG) e giorni-persona.
type Task struct {
	Title string  `json:"title"`
	App   string  `json:"app,omitempty"`
	Start string  `json:"start,omitempty"`
	End   string  `json:"end,omitempty"`
	Days  float64 `json:"days,omitempty"`
}

// Proposal è la bozza di una richiesta nata in Discovery, con le evidenze citate,
// requisiti, criteri, impatti, stima e attività. Valid ne fissa i limiti.
type Proposal struct {
	Title        string   `json:"title"`
	Body         string   `json:"body"`
	Answer       string   `json:"answer,omitempty"`
	Confirmed    bool     `json:"confirmed,omitempty"`
	Evidence     []string `json:"evidence,omitempty"`
	Requirements []string `json:"requirements,omitempty"`
	Criteria     string   `json:"criteria,omitempty"`
	Impacts      string   `json:"impacts,omitempty"`
	Estimate     string   `json:"estimate,omitempty"`
	Tasks        []Task   `json:"tasks,omitempty"`
	// Needs sono le cose che servono da cui la bozza è nata: non escono con la pubblicazione.
	Needs []string `json:"needs,omitempty"`
	// Document dice che il testo viene dal documento della Discovery; Base è il testo che la richiesta aveva prima, se
	// c'era già. Apps sono le applicazioni da proporre a chi ne analizza gli impatti.
	Document bool          `json:"document,omitempty"`
	Base     string        `json:"base,omitempty"`
	Apps     []ProposalApp `json:"apps,omitempty"`
	// Fields e Questions sono la parte del documento che nella richiesta non sta nella descrizione: i campi di testo
	// che la raccolgono e le cose da decidere, ciascuna con chi risponde.
	Fields    []ProposalField    `json:"fields,omitempty"`
	Questions []ProposalQuestion `json:"questions,omitempty"`
}

// ProposalField è un campo della richiesta che il documento riempie. Base è il testo che la richiesta aveva già.
type ProposalField struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Base string `json:"base,omitempty"`
	Text string `json:"text"`
}

// Full è il testo del campo come arriva nella richiesta: quello che c'era, poi quello del documento.
func (f ProposalField) Full() string { return strings.TrimSpace(f.Base + "\n\n" + f.Text) }

// ProposalQuestion è una cosa da decidere. Who è chi risponde, con le parole del documento.
type ProposalQuestion struct {
	Question string `json:"question"`
	Who      string `json:"who,omitempty"`
}

const (
	// MaxQuestions è quante domande accompagnano al più una richiesta.
	MaxQuestions = 30
	// MaxQuestion è la lunghezza massima di una domanda, in caratteri.
	MaxQuestion = 600
	// MaxWho è la lunghezza massima del nome di chi risponde.
	MaxWho = 200
	// maxFields è quanti campi può riempire un documento.
	maxFields = 30
)

// ProposalApp è un'applicazione che il documento cita, con che cosa le succede (Effect, come in DocumentApp) e perché. ID è
// vuoto se nel catalogo non c'è. Senza Effect è da cambiare: le bozze preparate prima tenevano solo quelle.
type ProposalApp struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Effect string `json:"effect,omitempty"`
	Reason string `json:"reason"`
}

// ToChange dice se l'applicazione va creata o modificata.
func (a ProposalApp) ToChange() bool {
	return a.Effect == "" || a.Effect == "change" || a.Effect == "new"
}

// maxBody è quanto può essere lungo il testo di una bozza: ci sta un documento intero, insieme al testo che la
// richiesta aveva già.
const maxBody = 18000

// Record è una versione di una bozza di richiesta: tipo, numero di versione, autore e
// contenuto.
type Record struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Version int       `json:"version"`
	Name    string    `json:"name"`
	At      time.Time `json:"at"`
	Content Proposal  `json:"content"`
}

// Source è una fonte caricata in Discovery (intervista, documento, nota) in una
// versione; Mine dice se è di chi legge e Private se è riservata all'autore.
type Source struct {
	ID      string    `json:"id"`
	Version int       `json:"version"`
	Name    string    `json:"name"`
	Title   string    `json:"title"`
	Kind    string    `json:"kind"`
	Private bool      `json:"private"`
	At      time.Time `json:"at"`
	Mine    bool      `json:"mine"`
	Body    string    `json:"body,omitempty"`
	// Excerpt è l'inizio del testo, negli elenchi che non portano il testo intero.
	Excerpt string `json:"excerpt,omitempty"`
}

// Hash restituisce lo sha256 del testo in esadecimale, per riconoscere un contenuto già visto.
func Hash(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

// Valid dice se s è un testo accettabile: non vuoto dopo il taglio degli spazi, UTF-8
// valido, senza byte nullo e lungo al più max caratteri (non byte).
func Valid(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= max
}

// Valid controlla che la proposta sia del tipo ammesso (candidate) e rispetti i limiti:
// lunghezze dei testi, al più 15 requisiti,
// 25 attività con titoli diversi, giorni tra 0 e 5000 e date coerenti.
func (p Proposal) Valid(kind string) bool {
	return p.withinLimits(kind) && p.validRequirements() && p.validTasks() && p.validForRequest()
}

// validForRequest controlla i campi e le domande che vengono dal documento.
func (p Proposal) validForRequest() bool {
	if len(p.Fields) > maxFields || len(p.Questions) > MaxQuestions {
		return false
	}
	for _, f := range p.Fields {
		if f.Key == "" || !within(f.Name, 200) || !within(f.Full(), maxBody) {
			return false
		}
	}
	for _, q := range p.Questions {
		if !Valid(q.Question, MaxQuestion) || !within(q.Who, MaxWho) {
			return false
		}
	}
	return true
}

// withinLimits controlla il tipo e i limiti di lunghezza dei campi di testo e degli elenchi.
func (p Proposal) withinLimits(kind string) bool {
	if kind != "candidate" || !Valid(p.Title, 160) || !Valid(p.Body, maxBody) || !within(p.Base, maxBody) || len(p.Apps) > MaxDocumentApps || len(p.Evidence) > 80 || len(p.Answer) > 4000 || len(p.Requirements) > 15 || len(p.Impacts) > 1800 || len(p.Estimate) > 800 || len(p.Criteria) > 1800 || len(p.Tasks) > 25 || len(p.Needs) > 15 {
		return false
	}
	return true
}

// validRequirements controlla che ogni requisito sia un testo valido e non troppo lungo.
func (p Proposal) validRequirements() bool {
	for _, r := range p.Requirements {
		if !Valid(r, 500) {
			return false
		}
	}
	return true
}

// validTasks controlla titoli distinti, durate e, se presenti, un intervallo di date coerente.
func (p Proposal) validTasks() bool {
	seen := map[string]bool{}
	for _, t := range p.Tasks {
		key := strings.ToLower(strings.TrimSpace(t.Title))
		if !Valid(t.Title, 150) || len(t.App) > 65 || seen[key] || t.Days < 0 || t.Days > 5000 {
			return false
		}
		seen[key] = true
		if t.Start != "" || t.End != "" {
			a, x := time.Parse(time.DateOnly, t.Start)
			b, y := time.Parse(time.DateOnly, t.End)
			if x != nil || y != nil || b.Before(a) {
				return false
			}
		}
	}
	return true
}

// Publication deliberately omits transcripts, citations, discussion and membership.
func (p Proposal) Publication() string {
	parts := []string{strings.TrimSpace(p.Body)}
	for _, v := range []string{strings.Join(p.Requirements, "\n"), p.Criteria, p.Impacts, p.Estimate} {
		if strings.TrimSpace(v) != "" {
			parts = append(parts, v)
		}
	}
	for _, t := range p.Tasks {
		line := t.Title
		if t.App != "" {
			line += " · " + t.App
		}
		if t.Start != "" {
			line += " · " + t.Start + " – " + t.End
		}
		if t.Days > 0 {
			line += fmt.Sprintf(" · %g gg", t.Days)
		}
		parts = append(parts, line)
	}
	return strings.Join(parts, "\n\n")
}

// Brief è tutto ciò che la richiesta ha ricevuto, in un testo solo: la descrizione, i campi e le domande.
func (p Proposal) Brief() string {
	parts := []string{p.Publication()}
	for _, f := range p.Fields {
		if text := f.Full(); text != "" {
			parts = append(parts, "## "+f.Name+"\n\n"+text)
		}
	}
	for _, q := range p.Questions {
		line := "- " + q.Question
		if q.Who != "" {
			line += " (" + q.Who + ")"
		}
		parts = append(parts, line)
	}
	return strings.Join(parts, "\n\n")
}
