package api

import (
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/db"
	"slices"
	"strings"
)

func managesDiscovery(h discoveryHead) bool   { return h.Access == "owner" || h.Access == "admin" }
func publishesDiscovery(h discoveryHead) bool { return managesDiscovery(h) || h.Access == "publish" }
func (s *Server) discoveryEdit(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (any, error) {
	ctx, id := e.ctx, h.ID
	if in.Action == "seen" {
		_, err := tx.Exec(ctx, `insert into discovery_reads(discovery_id,rev)values($1,$2) on conflict(tenant_id,discovery_id,member_id) do update set rev=greatest(discovery_reads.rev,excluded.rev)`, id, h.Rev)
		return map[string]bool{"ok": err == nil}, err
	}
	if in.Action == "context" {
		return s.discoveryContext(tx, e, h, in)
	}
	if in.Action == "preview" {
		return s.discoveryPreview(tx, e, h, in)
	}
	if in.Action == "end_override" && e.admin {
		_, err := tx.Exec(ctx, `delete from discovery_overrides where discovery_id=$1 and member_id=app_member() and session_hash=$2`, id, e.session)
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
		_, err = tx.Exec(ctx, `update discoveries set archived=$2 where id=$1`, id, in.Action == "archive")
	case "invite", "revoke":
		if !managesDiscovery(h) || !engine.IsUUID(in.Member) {
			return nil, engine.ErrForbidden
		}
		meta["member"] = in.Member
		if in.Action == "revoke" {
			_, err = tx.Exec(ctx, `delete from discovery_members where discovery_id=$1 and member_id=$2`, id, in.Member)
		} else {
			if !slices.Contains([]string{"read", "edit", "publish"}, in.Access) {
				return nil, engine.ErrForbidden
			}
			if err = e.member(tx, in.Member); err != nil {
				return nil, err
			}
			meta["access"] = in.Access
			tag, x := tx.Exec(ctx, `insert into discovery_members(discovery_id,member_id,access) select id,$2,$3 from discoveries where id=$1 and owner_id<>$2 on conflict(tenant_id,discovery_id,member_id) do update set access=excluded.access`, id, in.Member, in.Access)
			if x != nil {
				return nil, x
			}
			if tag.RowsAffected() != 1 {
				return nil, engine.ErrConflict
			}
		}
		if err == nil {
			_, err = tx.Exec(ctx, `delete from discovery_summaries where discovery_id=$1 and member_id=$2`, id, in.Member)
		}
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
			var ok bool
			err = tx.QueryRow(ctx, `select max(version)=$3 and bool_and(private=$4 and (author_id=app_member() or $5)) from discovery_sources where discovery_id=$1 and id=$2 having count(*)>0`, id, in.ID, in.Version, in.Private, h.Access == "admin").Scan(&ok)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.ErrConflict
			}
		}
		hash := dsc.Hash(strings.Join(strings.Fields(in.Text), " "))
		var dupe string
		err = tx.QueryRow(ctx, `select id::text from discovery_sources where discovery_id=$1 and digest=$2 and private=$3 limit 1`, id, hash, in.Private).Scan(&dupe)
		if err == nil {
			return map[string]any{"id": dupe, "duplicate": true}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		_, err = tx.Exec(ctx, `insert into discovery_sources(discovery_id,id,version,author_id,title,kind,body,digest,private) values($1,$2,$3,coalesce((select author_id from discovery_sources where discovery_id=$1 and id=$2 limit 1),app_member()),$4,$5,$6,$7,$8)`, id, in.ID, in.Version+1, in.Title, in.Kind, in.Text, hash, in.Private)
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
				var exists bool
				if err = tx.QueryRow(ctx, `select exists(select from discovery_notes where discovery_id=$1 and kind='vision')`, id).Scan(&exists); err != nil {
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
			var v int
			var confirmed bool
			err = tx.QueryRow(ctx, `select version,coalesce((content->>'confirmed')::boolean,false) from discovery_notes where discovery_id=$1 and id=$2 and kind=$3 order by version desc limit 1`, id, in.ID, in.Kind).Scan(&v, &confirmed)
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
			app, x := s.eng.Get(ctx, tx, e.actor, task.App)
			if x != nil || app.TypeKey != "application" || app.Key != task.App || app.StateCategory == "cancelled" {
				return nil, engine.ErrNotFound
			}
		}
		for _, ref := range in.Content.Evidence {
			var ok bool
			if err = tx.QueryRow(ctx, `select exists(select from discovery_sources where discovery_id=$1 and not private and id::text||':'||version::text=$2)`, id, ref).Scan(&ok); err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.ErrForbidden
			}
		}
		_, err = tx.Exec(ctx, `insert into discovery_notes(discovery_id,id,version,author_id,kind,content)values($1,$2,$3,app_member(),$4,$5)`, id, in.ID, in.Version+1, in.Kind, in.Content)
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
		if _, err = tx.Exec(ctx, `update discoveries set rev=rev+1,changed=now() where id=$1`, id); err != nil {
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
		hits, err := s.kb.Search(e.ctx, tx, e.actor, in.Title, in.Text)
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
		hits, err := guideCatalog(e.ctx, tx, in.Text, "")
		if err != nil {
			return nil, err
		}
		visible := []guideMatch{}
		for _, m := range hits {
			app, x := s.eng.Get(e.ctx, tx, e.actor, m.Key)
			if x != nil || app.TypeKey != "application" {
				continue
			}
			// Do not disclose unverified capability or dependency names from other objects.
			if m.Capability != "" {
				var ref string
				x = tx.QueryRow(e.ctx, `select c.id::text from elements c join ext_capability x on x.element_id=c.id join relations r on r.target_id=c.id and r.tenant_id=c.tenant_id join relation_types rt on rt.id=r.type_id and rt.tenant_id=c.tenant_id where r.source_id=$1 and c.title=$2 and rt.ea_category='capability' and not rt.archived and c.deleted_at is null and not c.is_draft order by c.id limit 1`, app.ID, m.Capability).Scan(&ref)
				if x == nil {
					_, x = s.eng.Get(e.ctx, tx, e.actor, ref)
				}
				if x != nil {
					m.Capability = ""
				}
			}
			if m.Via != "" && !slices.ContainsFunc(visible, func(v guideMatch) bool { return v.Code == m.Via }) {
				continue
			}
			visible = append(visible, m)
		}
		return map[string]any{"matches": visible}, nil
	}
	return nil, fmt.Errorf("%w", engine.ErrNotFound)
}
