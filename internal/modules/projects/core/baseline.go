package core

// Baseline del piano.
//
// Una baseline è una fotografia immutabile del piano: date e stima di ogni voce, inviluppo del
// progetto e budget delle richieste confluite. Le tabelle non si modificano né si cancellano
// (un trigger lo impedisce); la baseline in vigore è quella con il numero più alto. La prima la
// fissa chi pianifica il progetto, le successive nascono solo da una change request approvata.

// BaselineItem è una voce come era nella baseline.
type BaselineItem struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Key        string   `json:"key"`
	Title      string   `json:"title"`
	PhaseID    *string  `json:"phase_id"`
	Phase      *string  `json:"phase"`
	Start      *string  `json:"start"`
	End        *string  `json:"end"`
	EffortDays *float64 `json:"estimate_effort_days"`
	Restricted bool     `json:"restricted,omitempty"`
}
