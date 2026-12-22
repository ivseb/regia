package projects

type ItemCreated struct {
	ProjectID string `json:"project_id"`
}
type ItemActivity struct {
	Item string `json:"item"`
	Kind string `json:"kind,omitempty"`
}
type ScheduledDates struct {
	Start string `json:"start"`
	End   string `json:"end"`
}
type ProgressActivity struct {
	Percent float64 `json:"percent"`
	Note    string  `json:"note"`
}
type ProgressRecorded struct {
	Percent float64 `json:"percent"`
}
