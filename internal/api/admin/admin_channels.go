package admin

import (
	"context"
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/collab"
	"regia/internal/modules/report"
	"regia/internal/modules/requirements"
	"regia/internal/modules/risk"
)

// Una sola fotografia dello stato dell'oggetto per pagina. La lettura autorizzata non
// comporta automaticamente il diritto di caricare un file o esportare l'intero registro.
type accessScope struct {
	reasons      map[string]string
	fields       []engine.FieldView
	csvOff       bool
	reportID     string
	attachmentID string
}

func (s *Server) channelScope(ctx context.Context, tx pgx.Tx, el *engine.Element, off map[string]bool) (accessScope, error) {
	disabled := func(path string) bool { return shared.RequestOff(off, http.MethodGet, "/api/v1/"+path) }
	scope := accessScope{csvOff: disabled("elements/" + el.ID + "/requirements.csv"), reasons: map[string]string{}}
	fields, err := s.Engine.FieldViews(ctx, tx, el)
	if err != nil {
		return scope, err
	}
	scope.fields = fields
	scope.reasons["download"] = "hidden"
	scope.reasons["upload"] = "hidden"
	if s.Collab == nil || s.Collab.Files == nil {
		scope.reasons["download"] = "disabled"
		scope.reasons["upload"] = "disabled"
	} else {
		var err error
		if scope.attachmentID, err = collab.LatestAttachmentID(ctx, tx, el.ID); err != nil {
			return scope, err
		}
		if scope.attachmentID == "" {
			scope.reasons["download"] = "na"
		}
	}
	if el.TypeKey == requirements.RequestType || el.TypeKey == requirements.ProjectType {
		path := "status-reports/"
		if el.TypeKey == requirements.ProjectType {
			path = "project-reports/"
		}
		if disabled(path+"id/export.md") || s.Report == nil {
			scope.reasons["report"] = "disabled"
		} else {
			var err error
			if scope.reportID, err = report.LatestStatusReportID(ctx, tx, el.ID); err != nil {
				return scope, err
			}
			scope.reasons["report"] = "hidden"
			if scope.reportID == "" {
				scope.reasons["report"] = "na"
			}
		}
	}
	if el.TypeKey == requirements.ProjectType {
		scope.reasons["trace"] = "hidden"
		if disabled("projects/"+el.ID+"/traceability.csv") || s.TestManagement == nil {
			scope.reasons["trace"] = "disabled"
		}
	}
	if el.TypeKey == risk.RiskType {
		scope.reasons["riskCSV"] = "hidden"
		if disabled("risks.csv") || s.Risk == nil {
			scope.reasons["riskCSV"] = "disabled"
		}
	}
	return scope, nil
}

func (s *Server) channelDecisions(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, m *objectPerson, scope accessScope) error {
	var locks []*engine.FieldLock
	for i, field := range scope.fields {
		if field.Locked != nil {
			// Una copia: la stessa vista serve anche per le altre persone della diagnosi.
			l := *field.Locked
			scope.fields[i].Locked = &l
			locks = append(locks, &l)
		}
	}
	if err := s.Engine.LocksFor(ctx, tx, actor, el, locks...); err != nil {
		return err
	}
	for _, field := range scope.fields {
		decision := m.Write
		if decision.Allowed {
			switch {
			case field.Archived:
				decision = accessDecision{Reason: "archived"}
			case field.Locked != nil && !field.Locked.ByAdmin && !field.Locked.Correctable:
				decision = accessDecision{Reason: "locked", Detail: field.Locked.Until}
			case field.DataType == "computed":
				decision = accessDecision{Reason: "computed"}
			case field.Locked != nil && field.Locked.ByAdmin:
				decision = accessDecision{Allowed: true, Reason: "admin"}
			}
		}
		m.Fields = append(m.Fields, fieldAccess{Key: field.Key, Name: field.Name, Visible: field.Visible, Write: decision})
	}
	for key, reason := range scope.reasons {
		if reason != "hidden" {
			continue
		}
		var err error
		why := "readable"
		switch key {
		case "upload":
			_, err = s.Collab.PrepareUpload(ctx, tx, actor, el.ID)
			why = "upload"
		case "download":
			_, err = s.Collab.Download(ctx, tx, actor, scope.attachmentID)
		case "report":
			_, err = s.Report.Get(ctx, tx, actor, scope.reportID)
			why = "report"
		case "trace":
			_, err = s.TestManagement.TraceabilityScope(ctx, tx, actor, el.ID)
		case "riskCSV":
			if !shared.CanExportRiskRegister(actor) {
				err = engine.ErrForbidden
			}
			why = "register"
		default:
			continue
		}
		switch {
		case err == nil:
			m.Channels[key] = accessDecision{Allowed: true, Reason: why}
		case errors.Is(err, engine.ErrForbidden), errors.Is(err, engine.ErrNotFound):
			m.Channels[key] = accessDecision{Reason: "denied"}
		default:
			return err
		}
	}
	return nil
}
