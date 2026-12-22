package programs

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/programs/internal/programsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
	"strings"
)

// Report è la segnalazione di un'anomalia condivisa tra programma e team: dal programma e dall'applicazione si
// risale al team che riceverà il bug. Tutti i testi sono obbligatori; Origin è production, exploratory o
// delivery, Severity è critical, high, medium o low.
type Report struct {
	Program     string `json:"program"`
	Application string `json:"application"`
	Request     string `json:"request"`
	Headline    string `json:"headline"`
	Observed    string `json:"observed"`
	Expected    string `json:"expected"`
	Impact      string `json:"impact"`
	Urgency     string `json:"urgency"`
	Severity    string `json:"severity"`
	Origin      string `json:"origin"`
	Reason      string `json:"reason"`
}

func (r Report) valid() bool {
	if !engine.IsUUID(r.Request) || !engine.IsUUID(r.Program) || !engine.IsUUID(r.Application) {
		return false
	}
	if r.Origin != "production" && r.Origin != "exploratory" && r.Origin != "delivery" {
		return false
	}
	if !validSeverity(r.Severity) {
		return false
	}
	for _, s := range []string{r.Headline, r.Observed, r.Expected, r.Impact, r.Urgency} {
		if strings.TrimSpace(s) == "" || len(s) > 4000 {
			return false
		}
	}
	return len(r.Headline) <= 500
}
func validSeverity(s string) bool {
	return s == "critical" || s == "high" || s == "medium" || s == "low"
}

// ReportDefect crea solo il bug nel team configurato. La chiave della richiesta
// protegge anche dal doppio invio contemporaneo dopo una perdita di connessione.
func ReportDefect(ctx context.Context, tx pgx.Tx, eng *engine.Service, a engine.Actor, r Report) (string, error) {
	if !r.valid() {
		return "", invalid(ctx)
	}
	if err := audit.LockChain(ctx, tx); err != nil {
		return "", err
	}
	q := programsql.New(tx)
	t, err := q.DefectTeam(ctx, programsql.DefectTeamParams{Program: r.Program, Application: r.Application, Member: a.MemberID, Admin: engine.ActsAsAdmin(a)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.ErrForbidden
	}
	if err != nil {
		return "", err
	}
	id, err := q.ExistingDefect(ctx, programsql.ExistingDefectParams{Reporter: a.MemberID, Request: r.Request, Program: r.Program, Application: r.Application})
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	bug, err := eng.Create(ctx, tx, a, engine.CreateInput{SpaceKey: t.Key, TypeKey: "bug", Title: strings.TrimSpace(r.Headline), BodyText: r.Observed})
	if err != nil {
		return "", err
	}
	if bug.Confidential {
		return "", engine.ErrForbidden
	}
	err = q.InsertSharedDefect(ctx, programsql.InsertSharedDefectParams{Element: bug.ID, Program: r.Program, Application: r.Application, Team: t.ID,
		Reporter: a.MemberID, Request: r.Request, Ref: bug.Key, Headline: bug.Title, Observed: r.Observed, Expected: r.Expected, Impact: r.Impact,
		Urgency: r.Urgency, Severity: r.Severity, Origin: r.Origin})
	if err != nil {
		return "", err
	}
	err = q.InsertDefectCheck(ctx, programsql.InsertDefectCheckParams{Element: bug.ID, Member: a.MemberID})
	if err != nil {
		return "", err
	}
	if err = notifyParticipants(ctx, tx, a.MemberID, bug.ID); err != nil {
		return "", err
	}
	return bug.ID, record(ctx, tx, a, "defect.report", "bug", bug.ID, r.Reason)
}

// Defects dà l'elenco dei bug condivisi visibili alla persona, con le azioni che può fare su ciascuno.
// Il documento delle modifiche arriva già composto dal database.
func Defects(ctx context.Context, tx pgx.Tx, a engine.Actor) (json.RawMessage, error) {
	data, err := programsql.New(tx).DefectList(ctx, programsql.DefectListParams{Member: a.MemberID, Admin: engine.ActsAsAdmin(a)})
	if err != nil {
		return nil, err
	}
	var list []DefectView
	if err = json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	for i := range list {
		d := &list[i]
		p := participant{Stage: d.Stage, Technical: d.Technical, Verifier: d.Verifier}
		for _, action := range defectActions {
			if p.allows(action) {
				d.Actions = append(d.Actions, action)
			}
		}
	}
	return json.Marshal(list)
}

var defectActions = []string{"comment", "internal", "analysis", "fixing", "ready", "available", "withdraw", "verified", "reopened", "blocked"}

// Update è un passo sull'anomalia condivisa: un commento, una nota interna, un allegato o un cambio di fase
// (analysis, fixing, ready, available, withdraw, verified, reopened, blocked). Revision è quella letta da chi
// agisce e serve a rifiutare il passo se l'anomalia è cambiata nel frattempo.
type Update struct {
	Revision    int    `json:"revision"`
	Action      string `json:"action"`
	Message     string `json:"message"`
	Version     string `json:"version"`
	Environment string `json:"environment"`
	Reason      string `json:"reason"`
	File        string `json:"-"`
	Hash        string `json:"-"`
}
type participant struct {
	Stage               string
	Technical, Verifier bool
	Revision            int
}

func participantOf(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (participant, error) {
	row, err := programsql.New(tx).DefectParticipant(ctx, programsql.DefectParticipantParams{Member: a.MemberID, Admin: engine.ActsAsAdmin(a), ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return participant{}, engine.ErrNotFound
	}
	return participant{Stage: row.Stage, Technical: row.Technical, Verifier: row.Verifier, Revision: int(row.Revision)}, err
}

func (p participant) allows(action string) bool {
	switch action {
	case "comment", "attach":
		return true
	case "internal":
		return p.Technical
	case "analysis":
		return p.Technical && (p.Stage == "reported" || p.Stage == "reopened")
	case "fixing":
		return p.Technical && p.Stage == "analysis"
	case "ready":
		return p.Technical && p.Stage == "fixing"
	case "available":
		return p.Technical && (p.Stage == "ready" || p.Stage == "blocked")
	case "withdraw":
		return p.Technical && (p.Stage == "available" || p.Stage == "blocked")
	case "verified", "reopened", "blocked":
		return p.Verifier && p.Stage == "available"
	}
	return false
}

// ChangeDefect applica un passo all'anomalia condivisa: controlla che la persona partecipi e possa fare
// quell'azione nella fase attuale (chi amministra vale come verificatore) e, se l'azione cambia fase, che la
// revisione sia ancora quella letta, altrimenti ErrConflict. Registra l'aggiornamento, avvisa i partecipanti
// (tranne per le note interne) e scrive l'audit.
func ChangeDefect(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, u Update) error {
	if !engine.IsUUID(id) || len(u.Message) > 6000 {
		return invalid(ctx)
	}
	if err := audit.LockChain(ctx, tx); err != nil {
		return err
	}
	p, err := participantOf(ctx, tx, a, id)
	if err != nil {
		return err
	}
	if engine.ActsAsAdmin(a) {
		p.Verifier = true
	}
	if !p.allows(u.Action) {
		return engine.ErrForbidden
	}
	if !u.valid() {
		return invalid(ctx)
	}
	text := strings.TrimSpace(u.Message)
	if u.changesStage() {
		if u.Revision != p.Revision {
			return engine.ErrConflict
		}
		if err = changeStage(ctx, tx, a, id, u); err != nil {
			return err
		}
	}
	err = programsql.New(tx).InsertDefectUpdate(ctx, programsql.InsertDefectUpdateParams{Element: id, Author: a.MemberID, Action: u.Action,
		Message: text, Internal: u.Action == "internal", FileName: u.File, FileHash: u.Hash})
	if err != nil {
		return err
	}
	if u.Action != "internal" {
		if err = notifyParticipants(ctx, tx, a.MemberID, id); err != nil {
			return err
		}
	}
	return record(ctx, tx, a, "defect."+u.Action, "bug", id, u.Reason)
}

func changeStage(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, u Update) error {
	q := programsql.New(tx)
	stage := u.Action
	switch stage {
	case "withdraw":
		stage = "ready"
	case "verified":
		n, err := q.VerifyDefectChecks(ctx, programsql.VerifyDefectChecksParams{Element: id, Member: a.MemberID, Admin: engine.ActsAsAdmin(a)})
		if err != nil {
			return err
		}
		if n == 0 {
			return invalid(ctx)
		}
	case "reopened", "available":
		if err := q.ReopenDefectChecks(ctx, id); err != nil {
			return err
		}
	}
	rev, err := sqlval.Int32(u.Revision)
	if err != nil {
		return err
	}
	n, err := q.ChangeDefectStage(ctx, programsql.ChangeDefectStageParams{Element: id, Stage: stage, Version: u.Version, Environment: u.Environment, Revision: rev})
	if err == nil && n == 0 {
		return engine.ErrConflict
	}
	return err
}

// Evidence dà nome e impronta dell'allegato dell'anomalia, se la persona la può vedere; ErrNotFound se non
// esiste o è nascosta.
func Evidence(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (name, hash string, err error) {
	row, err := programsql.New(tx).DefectEvidence(ctx, programsql.DefectEvidenceParams{Member: a.MemberID, Admin: engine.ActsAsAdmin(a), ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.ErrNotFound
	}
	return row.FileName, row.FileHash, err
}

// MayAttach dice se la persona può allegare un file all'anomalia: basta che ne sia partecipante; altrimenti
// restituisce l'errore di visibilità.
func MayAttach(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	_, err := participantOf(ctx, tx, a, id)
	return err
}

func (u Update) changesStage() bool {
	return u.Action != "comment" && u.Action != "internal" && u.Action != "attach"
}

// Il riferimento interno consente di ricontrollare il destinatario prima
// della consegna. L'avviso non contiene chiavi, nomi né testo libero.
func notifyParticipants(ctx context.Context, tx pgx.Tx, actor, id string) error {
	ids, err := programsql.New(tx).DefectAudience(ctx, programsql.DefectAudienceParams{Element: id, Actor: actor})
	if err != nil {
		return err
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindProgram, ids, defectNotice{Defect: id})
	return err
}

func (u Update) valid() bool {
	text := strings.TrimSpace(u.Message)
	if (u.Action == "attach" && u.Hash == "") || (text == "" && u.Action != "attach" && u.Action != "verified") {
		return false
	}
	if u.Action == "available" && (strings.TrimSpace(u.Version) == "" || strings.TrimSpace(u.Environment) == "") {
		return false
	}
	return true
}
