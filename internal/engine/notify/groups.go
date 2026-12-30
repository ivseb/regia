package notify

import "slices"

// I gruppi in cui la persona sceglie i suoi avvisi: che cosa vuole l'avviso da chi lo riceve.
const (
	GroupWaiting = "waiting" // aspetta qualcosa da te
	GroupWork    = "work"    // riguarda il tuo lavoro
	GroupInfo    = "info"    // per conoscenza
)

// Un tipo che porta sia richieste sia esiti sta fra quelli che aspettano una risposta: spegnendolo si perderebbero anche
// le richieste.
var (
	waitingKinds = []string{KindApproval, KindMention, KindReview, KindSLA, KindReferent, KindRequirement, KindDocument, KindReport,
		KindProject, KindTimesheet, KindRisk, KindVulnerability, KindExternalService, KindAccess, KindConfigChange, KindAudit}
	infoKinds = []string{KindComment, KindPhase, KindOrg, KindAutomation, KindAI}
)

// GroupOf dice a quale gruppo appartiene un tipo; uno sconosciuto riguarda il proprio lavoro.
func GroupOf(kind string) string {
	switch {
	case slices.Contains(waitingKinds, kind):
		return GroupWaiting
	case slices.Contains(infoKinds, kind):
		return GroupInfo
	}
	return GroupWork
}
