package emergency

import "time"

// Contenuti del registro e delle notifiche: chiavi e tipi sono il contratto verso il registro e
// verso chi legge le notifiche.

type settingsAudit struct {
	Enabled bool `json:"enabled"`
	From    bool `json:"from"`
}

type roleAudit struct {
	Emergency bool `json:"emergency"`
}

type reviewDueAudit struct {
	Reviewers int `json:"reviewers"`
}

type reviewAudit struct {
	Outcome  string `json:"outcome"`
	MemberID string `json:"member_id"`
}

type requestAudit struct {
	Role      string    `json:"role"`
	UnitID    *string   `json:"unit_id"`
	ElementID *string   `json:"element_id"`
	Hours     int       `json:"hours"`
	Reason    string    `json:"reason"`
	EndsAt    time.Time `json:"ends_at"`
}

type reviewDueNotice struct {
	Event    string `json:"event"`
	Member   string `json:"member"`
	Target   string `json:"target"`
	AccessID string `json:"access_id"`
}

type requestNotice struct {
	Event    string `json:"event"`
	Member   string `json:"member"`
	Target   string `json:"target"`
	Hours    int    `json:"hours"`
	Until    string `json:"until"`
	AccessID string `json:"access_id"`
}
