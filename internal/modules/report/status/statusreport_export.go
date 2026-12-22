package status

import (
	"fmt"
	"strings"

	"regia/internal/modules/report/core"
)

// ---------------------------------------------------------------------------
// Export in Markdown

var ragIT = map[string]string{"green": "verde", "amber": "giallo", "red": "rosso"}

func euros(c int64, cur string) string {
	v := float64(c) / 100
	s := fmt.Sprintf("%.0f", v)
	// separatore delle migliaia all'italiana
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	out := b.String()
	if neg {
		out = "-" + out
	}
	if cur == "EUR" || cur == "" {
		return out + " €"
	}
	return out + " " + cur
}

// writeMarkdownData scrive l'elenco dei dati di avanzamento e di costo della fotografia.
func writeMarkdownData(b *strings.Builder, d core.Snapshot) {
	b.WriteString("\n## Dati al " + d.AsOf + "\n\n")
	if d.Schedule.ActualPct != nil {
		fmt.Fprintf(b, "- Lavoro completato: %.0f%% (atteso %.0f%%)\n", *d.Schedule.ActualPct, *d.Schedule.PlannedPct)
	}
	if pd := d.Project; pd != nil {
		fmt.Fprintf(b, "- Work package: %d, chiusi %d, in ritardo %d\n", d.Schedule.Tasks, d.Schedule.TasksDone, d.Schedule.TasksLate)
		fmt.Fprintf(b, "- Milestone: %d, raggiunte %d\n", pd.Milestones, pd.MilestonesDone)
		if pd.Baseline != nil && pd.VarianceDays != nil {
			fmt.Fprintf(b, "- Baseline %d: fine prevista %+d giorni lavorativi\n", *pd.Baseline, *pd.VarianceDays)
		}
		if n := len(pd.ScopeAdded) + len(pd.ScopeRemoved); n > 0 {
			fmt.Fprintf(b, "- Perimetro: %d voci aggiunte, %d tolte rispetto alla baseline\n", len(pd.ScopeAdded), len(pd.ScopeRemoved))
		}
	} else {
		fmt.Fprintf(b, "- Impatti: %d, rilasciati %d, in ritardo %d\n", d.Schedule.Tasks, d.Schedule.TasksDone, d.Schedule.TasksLate)
	}
	if d.Schedule.End != nil {
		fmt.Fprintf(b, "- Fine pianificata: %s\n", *d.Schedule.End)
	}
	if d.Schedule.Deadline != nil {
		fmt.Fprintf(b, "- Scadenza normativa: %s\n", *d.Schedule.Deadline)
	}
	writeMarkdownCost(b, d)
}

// writeMarkdownCost scrive le righe di budget, consuntivo, earned value e valutazioni in ritardo.
func writeMarkdownCost(b *strings.Builder, d core.Snapshot) {
	if d.Cost.ApprovedCents != nil {
		fmt.Fprintf(b, "- Budget approvato: %s\n", euros(*d.Cost.ApprovedCents, d.Cost.Currency))
	}
	if !d.Cost.Hidden {
		fmt.Fprintf(b, "- Consuntivo: %s; impegnato: %s\n", euros(d.Cost.ActualCents, d.Cost.Currency), euros(d.Cost.CommittedCents, d.Cost.Currency))
	}
	if d.Cost.ConsumptionPct != nil {
		fmt.Fprintf(b, "- Consumo del budget: %.0f%%\n", *d.Cost.ConsumptionPct)
	}
	if d.Cost.CPI != nil || d.Cost.SPI != nil {
		f := func(v *float64) string {
			if v == nil {
				return "—"
			}
			return fmt.Sprintf("%.2f", *v)
		}
		fmt.Fprintf(b, "- Earned value: CPI %s, SPI %s\n", f(d.Cost.CPI), f(d.Cost.SPI))
	}
	if d.Project == nil {
		fmt.Fprintf(b, "- Valutazioni in ritardo: %d; impatti bloccati: %d\n", len(d.ReviewsLate), len(d.ImpactsBlocked))
	}
}

// Markdown è il report in testo, per incollarlo in un'email o in un wiki.
func Markdown(r *core.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Status report %s · %s\n\n", r.ElementKey, r.ElementTitle)
	period := r.PeriodEnd
	if r.PeriodStart != nil {
		period = *r.PeriodStart + " → " + r.PeriodEnd
	}
	fmt.Fprintf(&b, "Periodo: %s  \n", period)
	if r.Status == "draft" {
		b.WriteString("Stato: **bozza**  \n")
	} else if r.SubmittedAt != nil {
		who := ""
		if r.Author != nil {
			who = " da " + *r.Author
		}
		fmt.Fprintf(&b, "Inviato il %s%s  \n", r.SubmittedAt.Format("02/01/2006"), who)
	}
	if r.Data.Phase != "" {
		fmt.Fprintf(&b, "Fase: %s\n", r.Data.Phase)
	}
	b.WriteString("\n## Semafori\n\n| ambito | stato | nota |\n| --- | --- | --- |\n")
	for _, d := range dimLabels {
		v := map[string]string{"overall": r.Overall, "schedule": r.Schedule, "cost": r.Cost, "scope": r.Scope, "risk": r.Risk}[d.key]
		note := strings.ReplaceAll(r.Sections.Notes[d.key], "\n", " ")
		fmt.Fprintf(&b, "| %s | %s | %s |\n", d.label, strings.ToUpper(ragIT[v]), strings.ReplaceAll(note, "|", "/"))
	}
	sec := func(title, body string) {
		fmt.Fprintf(&b, "\n## %s\n\n", title)
		if strings.TrimSpace(body) == "" {
			b.WriteString("—\n")
			return
		}
		b.WriteString(strings.TrimSpace(body) + "\n")
	}
	sec("Sintesi", r.Sections.Summary)
	sec("Attività svolte", r.Sections.Done)
	sec("Prossime attività", r.Sections.Next)
	sec("Rischi e problemi", r.Sections.Risks)
	sec("Richieste di decisione", r.Sections.Decisions)

	writeMarkdownData(&b, r.Data)
	if r.AcknowledgedAt != nil && r.Acknowledger != nil {
		fmt.Fprintf(&b, "\nPresa visione: %s, %s\n", *r.Acknowledger, r.AcknowledgedAt.Format("02/01/2006"))
	}
	return b.String()
}
