package deadlines

// Contenuto del registro per le classi di deroga: stesse chiavi di sempre, tipi fissi.

type classCreateAudit struct {
	Key         string `json:"key"`
	MaxDays     int    `json:"max_days"`
	MaxRenewals int    `json:"max_renewals"`
}

type classUpdateAudit struct {
	Key         string `json:"key"`
	MaxDays     int    `json:"max_days"`
	MaxRenewals int    `json:"max_renewals"`
	Archived    bool   `json:"archived"`
}
