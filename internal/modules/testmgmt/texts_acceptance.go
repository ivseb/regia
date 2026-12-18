package testmgmt

import "regia/internal/platform/i18n"

// Testi del server per criteri di uscita, accettazione e matrice di tracciabilità: si scrivono nella
// lingua di chi agisce.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"testing.exit.items": {It: " ({items})", En: " ({items})"},

		"testing.exit.requirements.empty": {It: "Perimetro da definire. Collega i casi applicabili agli elementi da verificare.", En: "Scope missing. Link applicable cases to the items to be verified."},
		"testing.exit.executed.empty":     {It: "Nessun caso applicabile. Verifica il piano prima della firma.", En: "No applicable cases. Review the plan before signing."},
		"testing.exit.executed.ok":        {It: "Conclusi {got} casi su {total}: la soglia del {want}% è raggiunta", En: "Run {got} of {total} cases: the {want}% threshold is met"},
		"testing.exit.executed.no":        {It: "Conclusi {got} su {total}: ne mancano {missing}", En: "Run {got} of {total}: {missing} still to run"},
		"testing.exit.failed.ok":          {It: "Casi falliti: {got} (se ne tollerano {want})", En: "Failed cases: {got} ({want} tolerated)"},
		"testing.exit.failed.no":          {It: "{got} casi falliti, se ne tollerano {want}", En: "{got} failed cases, {want} tolerated"},
		"testing.exit.blocked.ok":         {It: "Casi bloccati: {got} (se ne tollerano {want})", En: "Blocked cases: {got} ({want} tolerated)"},
		"testing.exit.blocked.no":         {It: "{got} casi bloccati, se ne tollerano {want}", En: "{got} blocked cases, {want} tolerated"},

		"testing.exit.defects_critical.ok": {It: "Difetti critici aperti: {got} (se ne tollerano {want})", En: "Open critical defects: {got} ({want} tolerated)"},
		"testing.exit.defects_critical.no": {It: "{got} difetti critici aperti, se ne tollerano {want}", En: "{got} open critical defects, {want} tolerated"},
		"testing.exit.defects_high.ok":     {It: "Difetti alti aperti: {got} (se ne tollerano {want})", En: "Open high defects: {got} ({want} tolerated)"},
		"testing.exit.defects_high.no":     {It: "{got} difetti alti aperti, se ne tollerano {want}", En: "{got} open high defects, {want} tolerated"},
		"testing.exit.defects_medium.ok":   {It: "Difetti medi aperti: {got} (se ne tollerano {want})", En: "Open medium defects: {got} ({want} tolerated)"},
		"testing.exit.defects_medium.no":   {It: "{got} difetti medi aperti, se ne tollerano {want}", En: "{got} open medium defects, {want} tolerated"},

		"testing.exit.requirements.ok": {It: "Elementi collegati ai casi del ciclo con almeno un esito finale ({got} su {total})", En: "Linked items with at least one final result ({got} of {total})"},
		"testing.exit.requirements.no": {It: "Solo {got} elementi collegati su {total} hanno un esito finale", En: "Only {got} of {total} linked items have a final result"},

		"testing.acceptance.label": {It: "Accettazione del business: {cycle}", En: "Business acceptance: {cycle}"},

		"testing.acceptance.activity.decayed": {It: "Firma decaduta: nuovo esito su {case}", En: "Signature lapsed: new result on {case}"},

		"testing.trace.col.business":      {It: "Requisito di business", En: "Business requirement"},
		"testing.trace.col.functional":    {It: "Requisito funzionale", En: "Functional requirement"},
		"testing.trace.col.type":          {It: "Tipo", En: "Type"},
		"testing.trace.col.state":         {It: "Stato", En: "State"},
		"testing.trace.col.cases":         {It: "Casi di test", En: "Test cases"},
		"testing.trace.col.defects":       {It: "Difetti aperti", En: "Open defects"},
		"testing.trace.col.source":        {It: "Origine", En: "Source"},
		"testing.trace.col.method":        {It: "Metodo di verifica", En: "Verification method"},
		"testing.trace.col.coverage":      {It: "Copertura", En: "Coverage"},
		"testing.trace.covered":           {It: "coperto", En: "covered"},
		"testing.trace.uncovered":         {It: "non coperto", En: "not covered"},
		"testing.trace.noCase":            {It: "senza caso associato", En: "no linked test case"},
		"testing.trace.kind.sistema":      {It: "Esito sistema", En: "System result"},
		"testing.trace.kind.integrazione": {It: "Esito integrazione", En: "Integration result"},
		"testing.trace.kind.accettazione": {It: "Esito accettazione", En: "Acceptance result"},
		"testing.trace.kind.regressione":  {It: "Esito regressione", En: "Regression result"},
		"testing.trace.kind.prestazioni":  {It: "Esito prestazioni", En: "Performance result"},
		"testing.trace.kind.sicurezza":    {It: "Esito sicurezza", En: "Security result"},
		"testing.trace.outcome.passed":    {It: "superato", En: "passed"},
		"testing.trace.outcome.failed":    {It: "fallito", En: "failed"},
		"testing.trace.outcome.blocked":   {It: "bloccato", En: "blocked"},
		"testing.trace.outcome.no_run":    {It: "non eseguito", En: "not run"},
		"testing.trace.type.requirement":  {It: "Requisito", En: "Requirement"},
	})
}
