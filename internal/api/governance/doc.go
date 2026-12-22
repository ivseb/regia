// Package governance serve gli organi collegiali: organi, membri e sedute (/api/v1/governance/bodies, /meetings,
// /proposals), il CAB (/api/v1/devsecops/cab), i modelli di change (/api/v1/change-models) e le
// condizioni di approvazione. Richiede una sessione con organizzazione attiva; quorum, ruoli di
// presidente e segretario e decisioni sono verificati da internal/modules/governance.
package governance
