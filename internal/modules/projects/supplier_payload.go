package projects

type decisionPayload struct {
	Note string `json:"note"`
}
type deliverablePayload struct {
	Deliverable string `json:"deliverable"`
}
type deliveryPayload struct {
	Deliverable string `json:"deliverable"`
	Note        string `json:"note"`
}

type pmNotice struct {
	Event string `json:"event"`
	NoPM  bool   `json:"no_pm,omitempty"`
}

func (n *pmNotice) setEvent(event string, noPM bool) {
	n.Event, n.NoPM = event, noPM
}

type claimNotice struct {
	pmNotice
	WorkPackage string `json:"work_package"`
	Number      int    `json:"number"`
}

type deliveryNotice struct {
	pmNotice
	Deliverable string `json:"deliverable"`
}
