//go:build devtools

package fakeai

import (
	"encoding/json"
	"slices"
	"strings"

	"regia/internal/ai"
	"regia/internal/ai/interview"
)

type interviewAnswer struct {
	Reply    string            `json:"reply"`
	Fields   map[string]string `json:"fields"`
	Form     map[string]string `json:"form"`
	By       string            `json:"by"`
	Question string            `json:"question"`
	About    string            `json:"about"`
	Choices  []string          `json:"choices"`
	Ask      *interview.Ask    `json:"ask"`
}

// interviewRules racconta sempre la stessa storia: quanto pesa, le voci obbligatorie del modulo, entro quando, fine.
func interviewRules(req ai.Request) (Step, bool) {
	if !strings.HasPrefix(req.System, interview.Marker) {
		return Step{}, false
	}
	var in interview.Input
	if json.Unmarshal([]byte(req.Messages[len(req.Messages)-1].Text), &in) != nil || len(in.Turns) == 0 {
		return Step{Text: "?"}, true
	}
	last := in.Turns[len(in.Turns)-1]
	fields, form := map[string]string{}, map[string]string{}
	out := interviewAnswer{Reply: "Capito.", Fields: fields, Form: form}
	asked := ""
	if n := len(in.Turns); n > 1 {
		asked = in.Turns[n-2].Question
	}
	said := last.Said
	if last.Unknown {
		said = "Da chiarire."
	}
	switch {
	case asked == "":
		out.Reply = "Capito: il cliente deve saperlo senza telefonare."
		fields["title"], fields["summary"] = "Avvisare i clienti quando arrivano i documenti", "I clienti telefonano per sapere se i documenti sono arrivati."
		fields["goal"] = "Il cliente riceve un messaggio quando i documenti sono arrivati."
		if last.File != "" {
			fields["example"] = "Dal file " + last.File
		}
	case strings.HasPrefix(asked, "Quante"):
		fields["weight"] = said
		if last.Unknown {
			out.Ask = &interview.Ask{Who: "Chi risponde al telefono", Message: "Ciao, quante telefonate al giorno arrivano sui documenti?"}
		}
	case strings.HasPrefix(asked, "Entro quando"):
		fields["constraint"] = said
		out.By = "2027-09-30"
	default:
		for _, q := range in.Form {
			if strings.HasPrefix(asked, q.Label) {
				form[q.Key] = said
			}
		}
	}
	question, about, choices := "", "", []string{}
	missing := slices.IndexFunc(in.Form, func(q interview.Question) bool { return q.Required && in.Filled[q.Key] == "" && form[q.Key] == "" })
	switch {
	case in.Filled["weight"] == "" && fields["weight"] == "":
		question, about, choices = "Quante telefonate sono, più o meno?", "weight", []string{"Qualcuna al giorno", "Decine al giorno", "Decine al giorno, molte di più dopo le grandinate e nei primi giorni di ogni mese"}
	case missing >= 0:
		q := in.Form[missing]
		question, about, choices = q.Label+"?", q.Key, q.Options
	case in.Filled["constraint"] == "" && fields["constraint"] == "":
		question, about, choices = "Entro quando ti serve?", "constraint", []string{"Prima dell’autunno", "Nessuna fretta"}
	}
	out.Question, out.About, out.Choices = question, about, choices
	raw, _ := json.Marshal(out)
	return Step{Text: string(raw)}, true
}
