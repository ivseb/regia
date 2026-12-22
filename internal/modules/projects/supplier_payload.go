package projects

type DecisionPayload struct {
	Note string `json:"note"`
}
type DeliverablePayload struct {
	Deliverable string `json:"deliverable"`
}
type DeliveryPayload struct {
	Deliverable string `json:"deliverable"`
	Note        string `json:"note"`
}

type PmNotice struct {
	Event string `json:"event"`
	NoPM  bool   `json:"no_pm,omitempty"`
}

func (n *PmNotice) SetEvent(event string, noPM bool) {
	n.Event, n.NoPM = event, noPM
}

type ClaimNotice struct {
	PmNotice
	WorkPackage string `json:"work_package"`
	Number      int    `json:"number"`
}

type DeliveryNotice struct {
	PmNotice
	Deliverable string `json:"deliverable"`
}
