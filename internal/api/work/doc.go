// Package work serve il lavoro dei team sotto /api/v1/work: spazi, elementi (epic, story, task, bug), sprint,
// operazioni in blocco, squadre, ore registrate e foglio ore (/api/v1/work/timesheet). Richiede una
// sessione con organizzazione attiva; le scritture chiedono element.write e le regole stanno in
// internal/modules/work.
package work
