// Package projects serve i progetti sotto /api/v1/projects: fasi con cancello, work package, attività, milestone,
// baseline, avanzamenti (/api/v1/progress-claims), consegne (/api/v1/deliverables), parti del progetto
// e collegamento alla richiesta. Richiede una sessione con organizzazione attiva; le scritture
// chiedono element.write sul progetto e le regole stanno in internal/modules/projects.
package projects
