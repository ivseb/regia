package testmgmt

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// caseChanges raccoglie ciò che è cambiato nel caso: finisce nel registro, solo con i campi toccati.
type caseChanges struct {
	StepsVersion  *int    `json:"steps_version,omitempty"`
	Folder        *string `json:"folder,omitempty"`
	Kind          *string `json:"kind,omitempty"`
	Application   *string `json:"application,omitempty"`
	AutomationKey *string `json:"automation_key,omitempty"`
	AssigneeID    *string `json:"assignee_id,omitempty"`
}

func (c caseChanges) empty() bool {
	return c.StepsVersion == nil && c.Folder == nil && c.Kind == nil && c.Application == nil && c.AutomationKey == nil && c.AssigneeID == nil
}

// UpdateCase modifica il caso; passi o precondizioni nuovi fanno una versione nuova.
func (s *Service) UpdateCase(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in CaseUpdate) (*CaseView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	cur, err := s.Case(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if !cur.Can.Edit {
		return nil, engine.ErrForbidden
	}
	q := testsql.New(tx)
	if err := q.LockCaseExt(ctx, cur.ID); err != nil {
		return nil, err
	}
	var ch caseChanges
	if err := s.updateCaseSteps(ctx, tx, actor, cur, in, &ch); err != nil {
		return nil, err
	}
	if err := s.updateCaseFields(ctx, tx, actor, cur, in, &ch); err != nil {
		return nil, err
	}
	if err := s.updateCaseAssignee(ctx, tx, actor, cur, in, &ch); err != nil {
		return nil, err
	}
	if ch.empty() {
		return cur, nil
	}
	if err := q.TouchElement(ctx, testsql.TouchElementParams{ID: cur.ID, MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.case.update", EntityType: CaseType, EntityID: cur.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, ch); err != nil {
		return nil, err
	}
	return s.Case(ctx, tx, actor, cur.ID)
}

// updateCaseSteps cambia precondizioni e passi; se differiscono dall'attuale nasce una versione nuova.
func (s *Service) updateCaseSteps(ctx context.Context, tx pgx.Tx, actor engine.Actor, cur *CaseView, in CaseUpdate, ch *caseChanges) error {
	if in.Preconditions == nil && in.Steps == nil {
		return nil
	}
	q := testsql.New(tx)
	v, err := q.CaseStepsVersion(ctx, cur.ID)
	if err != nil {
		return err
	}
	version := int(v)
	if in.StepsVersion != 0 && in.StepsVersion != version {
		return engine.InvalidCode("validation.testing.version_conflict", "steps", "qualcuno ha cambiato i passi nel frattempo: ricarica e riprova")
	}
	pre, steps := cur.Preconditions, cur.StepList
	if in.Preconditions != nil {
		pre = strings.TrimSpace(*in.Preconditions)
		if len(pre) > maxPrecond {
			return engine.TooLong("preconditions", maxPrecond, "precondizioni troppo lunghe")
		}
	}
	if in.Steps != nil {
		if steps, err = cleanSteps(*in.Steps); err != nil {
			return err
		}
	}
	if pre == cur.Preconditions && slices.Equal(steps, cur.StepList) {
		return nil
	}
	raw, err := json.Marshal(steps)
	if err != nil {
		return err
	}
	version++
	if err := q.SetCaseSteps(ctx, testsql.SetCaseStepsParams{ID: cur.ID, Preconditions: pre, Steps: raw, Version: int32(version)}); err != nil {
		return err
	}
	if err := saveVersion(ctx, tx, cur.ID, version, pre, raw, actor.MemberID); err != nil {
		return err
	}
	ch.StepsVersion = &version
	return nil
}

// updateCaseFields cambia cartella, tipo, applicazione e identificativo di automazione.
func (s *Service) updateCaseFields(ctx context.Context, tx pgx.Tx, actor engine.Actor, cur *CaseView, in CaseUpdate, ch *caseChanges) error {
	q := testsql.New(tx)
	if in.FolderID != nil {
		var folder *string
		if *in.FolderID != "" {
			fsp, err := folderSpace(ctx, tx, *in.FolderID)
			if err != nil {
				return err
			}
			spaceID, err := q.ElementSpaceID(ctx, cur.ID)
			if err != nil {
				return err
			}
			if fsp != spaceID {
				return engine.InvalidCode("validation.testing.folder_parent", "folder_id", "la cartella è di un altro spazio")
			}
			folder = in.FolderID
		}
		if err := q.SetCaseFolder(ctx, testsql.SetCaseFolderParams{ID: cur.ID, FolderID: folder}); err != nil {
			return err
		}
		ch.Folder = in.FolderID
	}
	if in.Kind != nil {
		k, err := checkKind(*in.Kind)
		if err != nil {
			return err
		}
		if err := q.SetCaseKind(ctx, testsql.SetCaseKindParams{ID: cur.ID, Kind: k}); err != nil {
			return err
		}
		ch.Kind = &k
	}
	if in.Application != nil {
		var appID *string
		if strings.TrimSpace(*in.Application) != "" {
			app, err := s.appOf(ctx, tx, actor, *in.Application)
			if err != nil {
				return err
			}
			appID = &app.ID
		}
		if err := q.SetCaseApplication(ctx, testsql.SetCaseApplicationParams{ID: cur.ID, ApplicationID: appID}); err != nil {
			return automationErr(err)
		}
		ch.Application = in.Application
	}
	if in.AutomationKey != nil {
		a := strings.TrimSpace(*in.AutomationKey)
		if len(a) > 500 {
			return engine.TooLong("automation_key", 500, "identificativo troppo lungo")
		}
		if err := q.SetCaseAutomationKey(ctx, testsql.SetCaseAutomationKeyParams{ID: cur.ID, AutomationKey: a}); err != nil {
			return automationErr(err)
		}
		ch.AutomationKey = &a
	}
	return nil
}

// updateCaseAssignee cambia il responsabile del caso, se è davvero diverso, e lo scrive nella storia.
func (s *Service) updateCaseAssignee(ctx context.Context, tx pgx.Tx, actor engine.Actor, cur *CaseView, in CaseUpdate, ch *caseChanges) error {
	if in.Assignee == nil {
		return nil
	}
	was := ""
	if cur.Assignee != nil {
		was = cur.Assignee.ID
	}
	if *in.Assignee == was {
		return nil
	}
	q := testsql.New(tx)
	ok, err := q.ActiveMemberOrEmpty(ctx, *in.Assignee)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.member_not_found", "member_id", "membro inesistente o non attivo")
	}
	if err := q.SetElementAssignee(ctx, testsql.SetElementAssigneeParams{ID: cur.ID, AssigneeID: sqlval.OptionalString(*in.Assignee)}); err != nil {
		return err
	}
	now, err := casePerson(ctx, tx, *in.Assignee)
	if err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, cur.ID, actor.MemberID, "work", "assignee", personRef(now), personRef(cur.Assignee)); err != nil {
		return err
	}
	ch.AssigneeID = in.Assignee
	return nil
}
