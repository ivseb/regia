package teams

// teamMemberAudit è il registro di un cambio di persona nel team.
type teamMemberAudit struct {
	MemberID   string `json:"member_id"`
	Lead       *bool  `json:"lead,omitempty"`
	Allocation int    `json:"allocation_pct"`
}

// memberRefAudit riporta la sola persona toccata.
type memberRefAudit struct {
	MemberID string `json:"member_id"`
}

// absenceAudit è il registro della creazione di un'assenza.
type absenceAudit struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

// spaceAudit è il registro della creazione dello spazio di un team.
type spaceAudit struct {
	Key    string `json:"key"`
	TeamID string `json:"team_id"`
}
