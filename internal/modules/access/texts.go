package access

import "regia/internal/platform/i18n"

// Testi del server: sintesi dell'evidenza e intestazioni dell'esportazione, nella lingua di chi agisce.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"access.evidence.summary": {
			It: "Revisione degli accessi n. {number} «{title}», lanciata il {launched} e chiusa il {closed}. Voci: {total}. Decise da persone: confermate {keep}, revocate {revoke}. Non decise da nessuno e chiuse con la regola della campagna: {auto} (mantenute {auto_keep}, revocate {auto_revoke}). Esiti di tutte le revoche: eseguite {applied}, da fare nell'IdP {idp}, richieste all'applicazione {app}, da applicare {to_apply}, non riuscite {failed}. Revisori: {reviewers}.",
			En: "Access review no. {number} “{title}”, launched on {launched} and closed on {closed}. Items: {total}. Decided by people: confirmed {keep}, revoked {revoke}. Not decided by anyone and settled by the campaign rule: {auto} (kept {auto_keep}, revoked {auto_revoke}). Outcomes of all revocations: done {applied}, to do in the IdP {idp}, requested from the application {app}, to apply {to_apply}, failed {failed}. Reviewers: {reviewers}."},
		"access.evidence.no_grc": {It: "Evidenza non registrata: la conformità non è attiva in questa istanza.",
			En: "Evidence not recorded: compliance is not enabled on this instance."},
		"access.evidence.failed": {It: "Evidenza non registrata: {reason}", En: "Evidence not recorded: {reason}"},

		"access.csv.campaign":     {It: "Campagna", En: "Campaign"},
		"access.csv.kind":         {It: "Tipo", En: "Type"},
		"access.csv.subject":      {It: "Persona o conto", En: "Person or account"},
		"access.csv.email":        {It: "Email", En: "Email"},
		"access.csv.target":       {It: "Accesso", En: "Access"},
		"access.csv.reviewer":     {It: "Revisore", En: "Reviewer"},
		"access.csv.decision":     {It: "Decisione", En: "Decision"},
		"access.csv.decided_by":   {It: "Decisa da", En: "Decided by"},
		"access.csv.decided_at":   {It: "Decisa il", En: "Decided on"},
		"access.csv.auto":         {It: "Alla chiusura", En: "At closing"},
		"access.csv.note":         {It: "Nota", En: "Note"},
		"access.csv.outcome":      {It: "Esito", En: "Outcome"},
		"access.csv.outcome_code": {It: "Motivo", En: "Reason"},
		"access.csv.outcome_note": {It: "Nota dell'esito", En: "Outcome note"},
		"access.csv.outcome_by":   {It: "Eseguita da", En: "Done by"},
		"access.csv.outcome_at":   {It: "Eseguita il", En: "Done on"},
		"access.csv.yes":          {It: "sì", En: "yes"},

		"access.kind.role":            {It: "Ruolo", En: "Role"},
		"access.kind.group":           {It: "Gruppo", En: "Group"},
		"access.kind.group_role":      {It: "Ruolo del gruppo", En: "Group role"},
		"access.kind.unit_assignment": {It: "Incarico su unità o oggetto", En: "Assignment on a unit or object"},
		"access.kind.membership":      {It: "Accesso dell'esterno", En: "External access"},
		"access.kind.app_role":        {It: "Conto dell'applicazione", En: "Application account"},

		"access.decision.pending":     {It: "Da decidere", En: "Pending"},
		"access.decision.keep":        {It: "Confermato", En: "Kept"},
		"access.decision.revoke":      {It: "Revocato", En: "Revoked"},
		"access.decision.auto_keep":   {It: "Mantenuto alla chiusura (non deciso)", En: "Kept at closing (not decided)"},
		"access.decision.auto_revoke": {It: "Revocato alla chiusura (non deciso)", En: "Revoked at closing (not decided)"},

		"access.outcome.none":          {It: "—", En: "—"},
		"access.outcome.applied":       {It: "Tolto in Regia", En: "Removed in Regia"},
		"access.outcome.to_apply":      {It: "Da applicare", En: "To apply"},
		"access.outcome.idp_todo":      {It: "Da fare nell'IdP", En: "To do in the IdP"},
		"access.outcome.idp_done":      {It: "Fatto nell'IdP", En: "Done in the IdP"},
		"access.outcome.app_requested": {It: "Richiesto all'applicazione", En: "Requested from the application"},
		"access.outcome.app_verified":  {It: "Verificato dall'import", En: "Verified by import"},
		"access.outcome.manual_done":   {It: "Segnato eseguito", En: "Marked as done"},
		"access.outcome.gone":          {It: "Non c'era più", En: "Already gone"},
		"access.outcome.failed":        {It: "Non riuscito", En: "Failed"},
	})
}
