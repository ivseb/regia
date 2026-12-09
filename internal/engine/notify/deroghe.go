package notify

import "regia/internal/platform/i18n"

// Avvisi di deroghe ed eccezioni uniformi (C12): la ratifica in seduta delle decisioni prese fuori seduta e le tappe
// in ritardo dei piani di rimedio. Stanno qui, in un file a parte, per non toccare i testi degli altri avvisi.
//   - approval / ratified, not_ratified: l'organo ha ratificato (o no) in seduta la decisione presa fuori seduta;
//     il payload porta stage (cosa si decideva), body (l'organo), note.
//   - vulnerability / vuln_plan_step_late: una tappa del piano di rimedio {exception} (tappa {step}) è scaduta il {due}.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.approval.ratified": {It: "{body} ha ratificato in seduta la decisione su {key} (fase {stage})",
			En: "{body} ratified in session the decision on {key} (phase {stage})"},
		"notify.approval.not_ratified": {It: "{body} non ha ratificato in seduta la decisione su {key} (fase {stage}): la decisione resta, ma va rivista",
			En: "{body} did not ratify in session the decision on {key} (phase {stage}): the decision stands, but it needs a review"},
		"notify.vuln.vuln_plan_step_late": {It: "Tappa {step} del piano di rimedio {exception} su {key} scaduta il {due}",
			En: "Step {step} of remediation plan {exception} on {key} was due on {due}"},
	})
}
