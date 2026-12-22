package importer

// Dati registrati nel registro d'audit e nella storia degli elementi: forma fissa, chiavi stabili.

type uploadPayload struct {
	Source     string `json:"source"`
	Rows       int    `json:"rows"`
	FileSHA256 string `json:"file_sha256"`
}

type startPayload struct {
	Resume bool `json:"resume"`
}

type donePayload struct {
	Created    int    `json:"created"`
	Updated    int    `json:"updated"`
	Comments   int    `json:"comments"`
	Worklogs   int    `json:"worklogs"`
	Relations  int    `json:"relations"`
	Errors     int    `json:"errors"`
	SpaceID    string `json:"space_id"`
	DurationMS int64  `json:"duration_ms"`
}

type rollbackPayload struct {
	Deleted  int `json:"deleted"`
	Kept     int `json:"kept"`
	Comments int `json:"comments"`
	Worklogs int `json:"worklogs"`
}

// sprintCreated è la voce di storia di uno sprint creato dall'import.
type sprintCreated struct {
	Source string `json:"source"`
	Sprint string `json:"sprint"`
	RunID  string `json:"run_id"`
}
