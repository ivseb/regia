package changemodel

// Contenuti del registro e delle attività del modello: chiavi e tipi sono il contratto verso chi
// legge la cronologia.

type modelKeyAudit struct {
	Key string `json:"key"`
}

type revokeProposedAudit struct {
	Key        string `json:"key"`
	IncidentID string `json:"incident_id"`
}

type meetingAudit struct {
	MeetingID string `json:"meeting_id"`
}

type revokeProposedActivity struct {
	Reason   string `json:"reason"`
	Incident string `json:"incident"`
}

type revokeDismissedActivity struct {
	Note      string `json:"note"`
	MeetingID string `json:"meeting_id"`
}
