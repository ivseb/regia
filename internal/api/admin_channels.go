package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	disabled := func(path string) bool { return off[moduleForRequest(http.MethodGet, "/api/v1/"+path)] }
	scope := accessScope{csvOff: disabled("elements/" + el.ID + "/requirements.csv"), reasons: map[string]string{}}
	fields, err := s.eng.FieldViews(ctx, tx, el)
	if err != nil {
		return scope, err
	}
	scope.fields = fields
	scope.reasons["download"] = "hidden"
	scope.reasons["upload"] = "hidden"
	if s.collab == nil || s.collab.Files == nil {
		scope.reasons["download"] = "disabled"
		scope.reasons["upload"] = "disabled"
	} else {
		if err := tx.QueryRow(ctx, `select coalesce((select id::text from attachments where element_id=$1 and removed_at is null order by created_at desc,id limit 1),'')`, el.ID).Scan(&scope.attachmentID); err != nil {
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
		if disabled(path+"id/export.md") || s.report == nil {
			scope.reasons["report"] = "disabled"
		} else {
			if err := tx.QueryRow(ctx, `select coalesce((select id::text from status_reports where element_id=$1 order by period_end desc,id limit 1),'')`, el.ID).Scan(&scope.reportID); err != nil {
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
		if disabled("projects/"+el.ID+"/traceability.csv") || s.tm == nil {
			scope.reasons["trace"] = "disabled"
		}
	}
	if el.TypeKey == risk.RiskType {
		scope.reasons["riskCSV"] = "hidden"
		if disabled("risks.csv") || s.risk == nil {
			scope.reasons["riskCSV"] = "disabled"
		}
	}
	return scope, nil
}

func (s *Server) channelDecisions(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, m *objectPerson, scope accessScope) error {
	for _, field := range scope.fields {
		decision := m.Write
		if decision.Allowed {
			switch {
			case field.Archived:
				decision = accessDecision{Reason: "archived"}
			case field.Locked != nil && !engine.ActsAsAdmin(actor):
				decision = accessDecision{Reason: "locked", Detail: field.Locked.Until}
			case field.DataType == "computed":
				decision = accessDecision{Reason: "computed"}
			case field.Locked != nil:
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
			_, err = s.collab.PrepareUpload(ctx, tx, actor, el.ID)
			why = "upload"
		case "download":
			_, err = s.collab.Download(ctx, tx, actor, scope.attachmentID)
		case "report":
			_, err = s.report.Get(ctx, tx, actor, scope.reportID)
			why = "report"
		case "trace":
			_, err = s.tm.TraceabilityScope(ctx, tx, actor, el.ID)
		case "riskCSV":
			if !canExportRiskRegister(actor) {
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
