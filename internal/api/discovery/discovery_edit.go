package discovery

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	guidedhttp "regia/internal/api/guided"
	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

func managesDiscovery(h discoveryHead) bool { return h.Access == "owner" || h.Access == "admin" }

func publishesDiscovery(h discoveryHead) bool { return managesDiscovery(h) || h.Access == "publish" }

func (s *Server) discoveryEdit(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (any, error) {
	ctx, id := e.ctx, h.ID
	if in.Action == "seen" {
		err := dsc.MarkRead(ctx, tx, id, h.Rev)
		return map[string]bool{"ok": err == nil}, err
	}
	if in.Action == "context" {
		return s.discoveryContext(tx, e, h, in)
	}
	if in.Action == "preview" {
		return s.discoveryPreview(tx, e, h, in)
	}
	if in.Action == "end_override" && e.admin {
		err := dsc.EndOverride(ctx, tx, id, e.session)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, e.auditDiscovery(tx, id, in.Action, nil)
	}
	if h.Access == "read" || (h.Archived && in.Action != "restore" && in.Action != "revoke") {
		return nil, engine.ErrForbidden
	}
	touched := true
	result := map[string]any{"id": id}
	var err error
	meta := map[string]any{}
	switch in.Action {
	case "archive", "restore":
		if !managesDiscovery(h) {
			return nil, engine.ErrForbidden
		}
		err = dsc.SetArchived(ctx, tx, id, in.Action == "archive")
	case "invite", "revoke":
		if !managesDiscovery(h) {
			return nil, engine.ErrForbidden
		}
		err = s.discoveryAccess(tx, e, h, in, meta)
	case "source":
		if !dsc.Valid(in.Title, 240) || !dsc.Valid(in.Text, 300000) || !slices.Contains([]string{"interview", "note", "document", "minutes"}, in.Kind) {
			return nil, engine.InvalidValue("source", "Verifica titolo e contenuto della fonte.")
		}
		if !in.Private && !in.Consent {
			return nil, engine.ErrForbidden
		}
		if in.ID == "" {
			in.ID = db.NewID()
			if in.Version != 0 {
				return nil, engine.ErrConflict
			}
		} else {
			if !engine.IsUUID(in.ID) {
				return nil, engine.ErrNotFound
			}
			ok, err := dsc.SourceIsCurrent(ctx, tx, id, in.ID, in.Version, in.Private, h.Access == "admin")
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.ErrConflict
			}
		}
		hash := dsc.Hash(strings.Join(strings.Fields(in.Text), " "))
		var dupe string
		dupe, err = dsc.DuplicateSource(ctx, tx, id, hash, in.Private)
		if err == nil {
			return map[string]any{"id": dupe, "duplicate": true}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		err = dsc.InsertSource(ctx, tx, id, in.ID, in.Version+1, in.Title, in.Kind, in.Text, hash, in.Private)
		touched = !in.Private
		result["id"] = in.ID
	case "note":
		if !in.Content.Valid(in.Kind) {
			return nil, engine.InvalidValue("content", "Verifica testo, date, requisiti e titoli delle attività.")
		}
		if in.Content.Confirmed && !publishesDiscovery(h) {
			return nil, engine.ErrForbidden
		}
		if in.ID == "" {
			if in.Version != 0 {
				return nil, engine.ErrConflict
			}
			if in.Kind == "vision" {
				exists, err := dsc.HasVision(ctx, tx, id)
				if err != nil {
					return nil, err
				}
				if exists {
					return nil, engine.ErrConflict
				}
			}
			in.ID = db.NewID()
		} else {
			if !engine.IsUUID(in.ID) {
				return nil, engine.ErrNotFound
			}
			v, confirmed, err := dsc.LatestNoteState(ctx, tx, id, in.ID, in.Kind)
			if err != nil {
				return nil, err
			}
			if v != in.Version {
				return nil, engine.ErrConflict
			}
			if confirmed && !publishesDiscovery(h) {
				return nil, engine.ErrForbidden
			}
		}
		for _, task := range in.Content.Tasks {
			if task.App == "" {
				continue
			}
			if e.off["architecture"] || !e.actor.Has("element.read") {
				return nil, engine.ErrForbidden
			}
			app, x := s.Engine.Get(ctx, tx, e.actor, task.App)
			if x != nil || app.TypeKey != "application" || app.Key != task.App || app.StateCategory == "cancelled" {
				return nil, engine.ErrNotFound
			}
		}
		for _, ref := range in.Content.Evidence {
			ok, err := dsc.PublicSourceExists(ctx, tx, id, ref)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.ErrForbidden
			}
		}
		err = dsc.InsertNote(ctx, tx, id, in.ID, in.Version+1, in.Kind, in.Content)
		result["id"] = in.ID
	case "publish", "transfer", "project":
		if !publishesDiscovery(h) || !in.Consent || e.off["demand"] {
			return nil, engine.ErrForbidden
		}
		if in.Action == "publish" {
			result["requests"], err = s.publishDiscovery(tx, e, h, in)
		} else {
			result["project"], err = s.transferDiscovery(tx, e, h, in)
		}
	default:
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if touched {
		if err = dsc.Touch(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	if in.Action == "source" || in.Action == "note" {
		meta["entry"] = in.ID
		meta["version"] = in.Version + 1
	}
	return result, e.auditDiscovery(tx, id, in.Action, meta)
}

func (s *Server) discoveryContext(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (any, error) {
	if !dsc.Valid(in.Text, 5000) {
		return nil, engine.InvalidValue("q", "Indica cosa cercare.")
	}
	switch in.Kind {
	case "knowledge":
		if e.off["knowledge"] || !dsc.Valid(in.Title, 80) {
			return nil, engine.ErrForbidden
		}
		hits, err := s.Knowledge.Search(e.ctx, tx, e.actor, in.Title, in.Text)
		if err != nil {
			return nil, err
		}
		if len(hits) > 8 {
			hits = hits[:8]
		}
		return map[string]any{"hits": hits}, nil
	case "architecture":
		if e.off["architecture"] || !e.actor.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		hits, err := guidedhttp.GuideCatalog(e.ctx, tx, in.Text, "")
		if err != nil {
			return nil, err
		}
		visible := []guidedhttp.GuideMatch{}
		for _, m := range hits {
			app, x := s.Engine.Get(e.ctx, tx, e.actor, m.Key)
			if x != nil || app.TypeKey != "application" {
				continue
			}
			// Do not disclose unverified capability or dependency names from other objects.
			if m.Capability != "" {
				var ref string
				ref, x = dsc.ApplicationCapabilityRef(e.ctx, tx, app.ID, m.Capability)
				if x == nil {
					_, x = s.Engine.Get(e.ctx, tx, e.actor, ref)
				}
				if x != nil {
					m.Capability = ""
				}
			}
			if m.Via != "" && !slices.ContainsFunc(visible, func(v guidedhttp.GuideMatch) bool { return v.Code == m.Via }) {
				continue
			}
			visible = append(visible, m)
		}
		return map[string]any{"matches": visible}, nil
	}
	return nil, fmt.Errorf("%w", engine.ErrNotFound)
}

// discoveryAccess dà o toglie un incarico sulla Discovery: chi lo tiene, il livello, il motivo e le date
// finiscono nel registro come per gli altri incarichi.
func (s *Server) discoveryAccess(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, meta map[string]any) error {
	holder := dsc.Holder{Member: in.Member, Group: in.Group, Unit: in.HolderUnit}
	payload := map[string]any{"discovery_id": h.ID, "reason": strings.TrimSpace(in.Reason)}
	if in.Action == "revoke" {
		if in.ID == "" {
			// Senza un incarico preciso si chiudono tutti quelli del titolare.
			if err := dsc.RevokeHolder(e.ctx, tx, e.actor, h.ID, holder, in.Reason); err != nil {
				return err
			}
			if err := e.assignmentRecord(tx, "assignment.revoke", h.ID, holder, payload); err != nil {
				return err
			}
		} else {
			gone, err := dsc.Revoke(e.ctx, tx, e.actor, h.ID, in.ID, in.Reason)
			if err != nil {
				return err
			}
			holder = gone.Holder
			payload["role_id"] = gone.RoleID
			meta["assignment"] = in.ID
			if err = e.assignmentRecord(tx, "assignment.revoke", in.ID, holder, payload); err != nil {
				return err
			}
		}
	} else {
		if !slices.Contains([]string{"read", "edit", "publish"}, in.Access) {
			return engine.ErrForbidden
		}
		if in.Member != "" {
			if err := e.member(tx, in.Member); err != nil {
				return err
			}
		}
		granted, err := dsc.Assign(e.ctx, tx, e.actor, h.ID, dsc.Grant{Holder: holder, Access: in.Access, Reason: in.Reason, Until: in.Until})
		if err != nil {
			return err
		}
		payload["role_id"], payload["until"], payload["origin"] = granted.RoleID, in.Until, "manual"
		meta["access"], meta["assignment"] = in.Access, granted.ID
		if err = e.assignmentRecord(tx, "assignment.create", granted.ID, holder, payload); err != nil {
			return err
		}
	}
	meta["holder"] = map[string]string{"member": holder.Member, "group": holder.Group, "unit": holder.Unit}
	meta["reason"] = payload["reason"]
	return dsc.ForgetSummaries(e.ctx, tx, h.ID, holder)
}

func (e *discoveryEnv) assignmentRecord(tx pgx.Tx, action, id string, h dsc.Holder, payload map[string]any) error {
	payload["member_id"], payload["group_id"], payload["holder_unit_id"] = h.Member, h.Group, h.Unit
	return audit.Append(e.ctx, tx, audit.Event{ActorAccountID: e.actor.AccountID, ActorMemberID: e.actor.MemberID, IP: e.actor.IP,
		Action: action, EntityType: "role_assignment", EntityID: id, Payload: payload})
}
