package work

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	grchttp "regia/internal/api/grc"
	"regia/internal/api/shared"
	"regia/internal/modules/finance"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) tempoRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/work/timesheet", shared.InTenant(s.tsGet))
	mux.HandleFunc("PUT /api/v1/work/timesheet/cells", shared.InTenant(s.tsCells))
	mux.HandleFunc("POST /api/v1/work/timesheet/copy", shared.InTenant(s.tsCopy))
	mux.HandleFunc("POST /api/v1/work/timesheet/submit", shared.InTenant(s.tsSubmit))
	mux.HandleFunc("POST /api/v1/work/timesheet/withdraw", shared.InTenant(s.tsWithdraw))
	mux.HandleFunc("POST /api/v1/work/timesheet/decide", shared.InTenant(s.tsDecide))
	mux.HandleFunc("POST /api/v1/work/timesheet/reopen", shared.InTenant(s.tsReopen))
	mux.HandleFunc("POST /api/v1/work/timesheet/correction", shared.InTenant(s.tsCorrection))
	mux.HandleFunc("POST /api/v1/work/timesheet/correction/decline", shared.InTenant(s.tsDeclineCorrection))
	mux.HandleFunc("GET /api/v1/work/timesheet/pending", shared.InTenant(s.tsPending))
	mux.HandleFunc("GET /api/v1/work/time/settings", shared.InTenant(s.timeSettings))
	mux.HandleFunc("PUT /api/v1/work/time/settings", shared.InTenant(s.saveTimeSettings))
	mux.HandleFunc("GET /api/v1/work/time/report", shared.InTenant(s.timeReport))
	mux.HandleFunc("GET /api/v1/work/time/records", shared.InTenant(s.timeRecords))

	mux.HandleFunc("GET /api/v1/work/bulk/context", shared.InTenant(s.bulkContext))
	mux.HandleFunc("POST /api/v1/work/bulk", shared.InTenant(s.bulkRun))
	mux.HandleFunc("GET /api/v1/work/bulk/last", shared.InTenant(s.bulkLast))
	mux.HandleFunc("POST /api/v1/work/bulk/undo", shared.InTenant(s.bulkUndo))

	mux.HandleFunc("GET /api/v1/work/teams", shared.InTenant(s.workTeams))
	mux.HandleFunc("PUT /api/v1/work/teams/{id}/members", shared.InTenant(s.saveTeamMember))
	mux.HandleFunc("DELETE /api/v1/work/teams/{id}/members/{member}", shared.InTenant(s.removeTeamMember))
	mux.HandleFunc("GET /api/v1/work/absences", shared.InTenant(s.listAbsences))
	mux.HandleFunc("POST /api/v1/work/absences", shared.InTenant(s.createAbsence))
	mux.HandleFunc("DELETE /api/v1/work/absences/{id}", shared.InTenant(s.deleteAbsence))
}

// tsGet restituisce il timesheet di una settimana, proprio o di un'altra persona (parametro member) se chi chiama può vederlo.
func (s *Server) tsGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.Timesheet, error) {
		return s.Work.GetTimesheet(r.Context(), tx, shared.ActorOf(r, p), q.Get("week"), q.Get("member"))
	})
}

// costLogs calcola il costo delle registrazioni toccate, in una transazione separata con
// app.finance (chi registra non vede tariffe); se fallisce, il ricalcolo della Finanza le sistema.
func (s *Server) costLogs(r *http.Request, p *auth.Principal, ids []string) {
	if len(ids) == 0 {
		return
	}
	if err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{Finance: true}, func(tx pgx.Tx) error {
		_, err := finance.CostWorkLogs(r.Context(), tx, p.MemberID, ids)
		return err
	}); err != nil {
		s.Log.Warn("costo delle ore non calcolato", "error", err, "request_id", shared.RequestID(r.Context()))
	}
}

// tsCells imposta le ore di una o più celle del proprio timesheet e restituisce il timesheet della settimana.
func (s *Server) tsCells(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in timesheetCellsRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var res *work.CellsResult
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		res, err = s.Work.SetCells(r.Context(), tx, shared.ActorOf(r, p), in.Cells)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	s.costLogs(r, p, res.Logs)
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.Timesheet, error) {
		return s.Work.GetTimesheet(r.Context(), tx, shared.ActorOf(r, p), in.Week, "")
	})
}

// tsCopy copia le ore della settimana precedente nelle celle vuote della settimana indicata e restituisce il timesheet con il numero di celle copiate.
func (s *Server) tsCopy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in timesheetWeekRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var res *work.CellsResult
	var n int
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		res, n, err = s.Work.CopyWeek(r.Context(), tx, shared.ActorOf(r, p), in.Week)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	s.costLogs(r, p, res.Logs)
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (timesheetCopyResponse, error) {
		ts, err := s.Work.GetTimesheet(r.Context(), tx, shared.ActorOf(r, p), in.Week, "")
		return timesheetCopyResponse{Copied: n, Timesheet: ts}, err
	})
}

// tsSubmit invia la settimana del timesheet al responsabile; se l'organizzazione non richiede approvazione non c'è nulla da inviare.
func (s *Server) tsSubmit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in timesheetWeekRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.Timesheet, error) {
		return s.Work.SubmitWeek(r.Context(), tx, shared.ActorOf(r, p), in.Week)
	})
}

// tsWithdraw richiama una settimana inviata e non ancora decisa.
func (s *Server) tsWithdraw(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in timesheetWeekRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.Timesheet, error) {
		return s.Work.WithdrawWeek(r.Context(), tx, shared.ActorOf(r, p), in.Week)
	})
}

// tsDecide approva o respinge una settimana inviata. Chi ha inviato non decide la propria, salvo chi amministra l'organizzazione.
func (s *Server) tsDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.DecideInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.Timesheet, error) {
		return s.Work.DecideWeek(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// tsReopen riapre una settimana approvata, che torna in bozza; il motivo va nel registro.
func (s *Server) tsReopen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in timesheetMemberWeekRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Work.ReopenWeek(r.Context(), tx, shared.ActorOf(r, p), in.Member, in.Week, in.Reason)
	})
}

// Correzione delle ore approvate: la persona chiede, chi può riaprire lascia chiusa.
func (s *Server) tsCorrection(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in timesheetCorrectionRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.Timesheet, error) {
		return s.Work.RequestCorrection(r.Context(), tx, shared.ActorOf(r, p), in.Week, in.Reason)
	})
}

// tsDeclineCorrection lascia chiusa una settimana approvata e chiude con un motivo la richiesta di correzione.
func (s *Server) tsDeclineCorrection(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in timesheetMemberWeekRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.Timesheet, error) {
		return s.Work.DeclineCorrection(r.Context(), tx, shared.ActorOf(r, p), in.Member, in.Week, in.Reason)
	})
}

// tsPending elenca le settimane inviate che chi chiama può decidere.
func (s *Server) tsPending(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (pendingWeeksResponse, error) {
		items, err := s.Work.PendingWeeks(r.Context(), tx, shared.ActorOf(r, p))
		return pendingWeeksResponse{Items: items}, err
	})
}

// timeSettings restituisce le regole del tempo dell'organizzazione.
func (s *Server) timeSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.TimeSettings, error) {
		return s.Work.TimeSettings(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// saveTimeSettings aggiorna le regole del tempo dell'organizzazione.
func (s *Server) saveTimeSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.TimeSettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.TimeSettings, error) {
		return s.Work.SaveTimeSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func timeFilter(r *http.Request) work.TimeFilter {
	q := r.URL.Query()
	today := time.Now()
	from, to := q.Get("from"), q.Get("to")
	if from == "" {
		from = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	}
	if to == "" {
		to = today.Format(time.DateOnly)
	}
	return work.TimeFilter{From: from, To: to, Person: q.Get("person"), Team: q.Get("team"), Space: q.Get("space"),
		Epic: q.Get("epic"), Request: q.Get("request"), Element: q.Get("element"), Week: q.Get("week"), Month: q.Get("month")}
}

// timeReport restituisce il report delle ore raggruppato per una o due dimensioni (parametro group), anche in CSV con format=csv. I costi compaiono solo a chi può leggere la finanza.
func (s *Server) timeReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := timeFilter(r)
	d1, d2, _ := strings.Cut(q.Get("group"), ",")
	var rep *work.TimeReport
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		rep, err = s.Work.Report(r.Context(), tx, shared.ActorOf(r, p), f, d1, d2)
		return err
	})
	if err == nil && rep.CanCost {
		// I costi stanno nelle tabelle riservate: una seconda transazione, solo con finance.read.
		err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Finance: true}, func(tx pgx.Tx) error {
			costs, err := s.Work.ReportCosts(r.Context(), tx, shared.ActorOf(r, p), f, rep.Dim1, rep.Dim2)
			if err == nil {
				work.MergeCosts(rep, costs)
			}
			return err
		})
	}
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if q.Get("format") == "csv" {
		writeReportCSV(w, rep)
		return
	}
	shared.WriteJSON(w, http.StatusOK, rep)
}

var dimNames = map[string]string{"person": "Persona", "team": "Team", "space": "Spazio", "epic": "Epic", "request": "Richiesta",
	"element": "Elemento", "week": "Settimana", "month": "Mese"}

func hoursCSV(m int64) string {
	return strings.Replace(fmt.Sprintf("%.2f", float64(m)/60), ".", ",", 1)
}

func writeReportCSV(w http.ResponseWriter, rep *work.TimeReport) {
	var b bytes.Buffer
	b.WriteString("\xef\xbb\xbf") // Excel riconosce l'UTF-8
	cw := csv.NewWriter(&b)
	cw.Comma = ';'
	head := []string{dimNames[rep.Dim1]}
	if rep.Dim2 != "" {
		head = append(head, dimNames[rep.Dim2])
	}
	head = append(head, "Ore", "Stima (ore)", "Capacità (ore)")
	if rep.CanCost {
		head = append(head, "Costo", "Ore senza tariffa")
	}
	_ = cw.Write(head)
	row := func(a, c string, g work.ReportGroup) {
		out := []string{a}
		if rep.Dim2 != "" {
			out = append(out, c)
		}
		out = append(out, hoursCSV(g.Minutes), hoursCSV(g.Estimate))
		if g.Capacity != nil {
			out = append(out, hoursCSV(*g.Capacity))
		} else {
			out = append(out, "")
		}
		if rep.CanCost {
			if g.CostCents != nil {
				out = append(out, strings.Replace(fmt.Sprintf("%.2f", float64(*g.CostCents)/100), ".", ",", 1))
			} else {
				out = append(out, "")
			}
			// Le ore senza tariffa non hanno costo: si dicono a parte, non come zero.
			if g.CostMissingMinutes != nil {
				out = append(out, hoursCSV(*g.CostMissingMinutes))
			} else {
				out = append(out, "")
			}
		}
		_ = cw.Write(out)
	}
	for _, g := range rep.Groups {
		if len(g.Children) == 0 {
			row(g.Label, "", g)
			continue
		}
		for _, c := range g.Children {
			row(g.Label, c.Label, c)
		}
	}
	row("Totale", "", rep.Total)
	cw.Flush()
	grchttp.Download(w, "text/csv; charset=utf-8", "tempo-"+rep.From+"-"+rep.To+".csv", b.Bytes())
}

// timeRecords elenca le registrazioni di ore che corrispondono al filtro (al massimo 500), o le scarica in CSV con format=csv (fino a 20.000).
func (s *Server) timeRecords(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	f := timeFilter(r)
	csvOut := r.URL.Query().Get("format") == "csv"
	limit := 500
	if csvOut {
		limit = 20000
	}
	var out *work.TimeRecords
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Work.Records(r.Context(), tx, shared.ActorOf(r, p), f, limit)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if !csvOut {
		shared.WriteJSON(w, http.StatusOK, out)
		return
	}
	var b bytes.Buffer
	b.WriteString("\xef\xbb\xbf")
	cw := csv.NewWriter(&b)
	cw.Comma = ';'
	_ = cw.Write([]string{"Data", "Persona", "Elemento", "Titolo", "Spazio", "Epic", "Ore", "Nota"})
	for _, x := range out.Items {
		epic, text := "", ""
		if x.Epic != nil {
			epic = *x.Epic
		}
		if x.Text != nil {
			text = *x.Text
		}
		_ = cw.Write([]string{x.Date, x.Member, x.ElementKey, x.Title, x.Space, epic, hoursCSV(int64(x.Minutes)), text})
	}
	cw.Flush()
	grchttp.Download(w, "text/csv; charset=utf-8", "registrazioni-"+f.From+"-"+f.To+".csv", b.Bytes())
}

// bulkContext restituisce i valori ammessi per i comandi multipli su uno spazio, o per le richieste con type=request.
func (s *Server) bulkContext(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.BulkContext, error) {
		return s.Work.BulkContext(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("space"), r.URL.Query().Get("type") == work.RequestType)
	})
}

// bulkRun esegue un comando su più elementi insieme; con dry_run mostra solo l'esito.
func (s *Server) bulkRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.BulkInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.DryRun {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		shared.Quiet(r)
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.BulkResult, error) {
		return s.Work.Bulk(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// bulkLast restituisce l'ultimo comando multiplo annullabile di chi chiama, se ce n'è uno di meno di un giorno.
func (s *Server) bulkLast(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (lastBulkResponse, error) {
		l, err := s.Work.LastBulk(r.Context(), tx, shared.ActorOf(r, p))
		return lastBulkResponse{Last: l}, err
	})
}

// bulkUndo annulla l'ultimo comando multiplo di chi chiama; ciò che nel frattempo è cambiato non si tocca e si elenca tra i saltati.
func (s *Server) bulkUndo(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.UndoResult, error) {
		return s.Work.UndoBulk(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// workTeams elenca i team di lavoro.
func (s *Server) workTeams(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (teamsResponse, error) {
		items, err := s.Work.Teams(r.Context(), tx, shared.ActorOf(r, p))
		return teamsResponse{Items: items}, err
	})
}

// saveTeamMember aggiunge una persona a un team o ne cambia funzione e allocazione, e restituisce i team aggiornati.
func (s *Server) saveTeamMember(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.TeamMemberInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*teamsResponse, error) {
		if err := s.Work.SaveTeamMember(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in); err != nil {
			return nil, err
		}
		items, err := s.Work.Teams(r.Context(), tx, shared.ActorOf(r, p))
		return &teamsResponse{Items: items}, err
	})
}

// removeTeamMember toglie una persona da un team e restituisce i team aggiornati.
func (s *Server) removeTeamMember(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*teamsResponse, error) {
		if err := s.Work.RemoveTeamMember(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("member")); err != nil {
			return nil, err
		}
		items, err := s.Work.Teams(r.Context(), tx, shared.ActorOf(r, p))
		return &teamsResponse{Items: items}, err
	})
}

// listAbsences elenca le assenze di una persona, o di tutte per chi gestisce i team, nel periodo indicato.
func (s *Server) listAbsences(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (absencesResponse, error) {
		items, err := s.Work.ListAbsences(r.Context(), tx, shared.ActorOf(r, p), q.Get("member"), q.Get("from"), q.Get("to"))
		return absencesResponse{Items: items}, err
	})
}

// createAbsence registra un'assenza.
func (s *Server) createAbsence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.AbsenceInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*work.Absence, error) {
		return s.Work.CreateAbsence(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// deleteAbsence elimina un'assenza.
func (s *Server) deleteAbsence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Work.DeleteAbsence(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}
