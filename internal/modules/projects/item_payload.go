package projects

type itemCreated struct {
	ProjectID string `json:"project_id"`
}
type itemActivity struct {
	Item string `json:"item"`
	Kind string `json:"kind,omitempty"`
}
type scheduledDates struct {
	Start string `json:"start"`
	End   string `json:"end"`
}
type progressActivity struct {
	Percent float64 `json:"percent"`
	Note    string  `json:"note"`
}
type progressRecorded struct {
	Percent float64 `json:"percent"`
}
