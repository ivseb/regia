package finance

import (
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/xlsx"
)

// maxSheetUpload è il peso massimo di un foglio Excel da importare.
const maxSheetUpload = 20 << 20

// sheetRows sono le righe del primo foglio che ne ha, come testo.
type sheetRows struct {
	Rows [][]string `json:"rows"`
}

// readSheet legge un file Excel e ne restituisce le righe: non salva niente, la pagina le usa per riconoscere le colonne.
func (s *Server) readSheet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !shared.ActorOf(r, p).Has("finance.write") {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetUpload)
	var data []byte
	f, _, err := r.FormFile("file")
	if err == nil {
		data, err = io.ReadAll(f)
		_ = f.Close()
		_ = r.MultipartForm.RemoveAll()
	}
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "finance.sheet_too_large", "il foglio supera 20 MB: importalo in più volte")
			return
		}
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_body", "file non leggibile")
		return
	}
	financeJSON(s, w, r, p, true, http.StatusOK, func(pgx.Tx) (*sheetRows, error) {
		sheets, err := xlsx.Read(data)
		if err != nil {
			return nil, engine.InvalidCode("validation.finance.sheet_unreadable", "file", "il foglio non si legge: salvalo di nuovo come .xlsx o come CSV")
		}
		for _, sh := range sheets {
			if len(sh.Rows) > 0 {
				return &sheetRows{Rows: sh.Rows}, nil
			}
		}
		return &sheetRows{Rows: [][]string{}}, nil
	})
}
