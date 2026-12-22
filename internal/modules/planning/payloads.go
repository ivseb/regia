package planning

// Contenuti della storia e del registro della pianificazione: stesse chiavi di sempre, tipi fissi.

type windowPayload struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type changesAudit struct {
	Changes []Change `json:"changes"`
}
