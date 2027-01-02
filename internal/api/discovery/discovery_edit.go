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

func (s *Server) discoveryEdit(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (any, error) {
	if res, handled, err := s.discoveryReadOnlyAction(tx, e, h, in); handled {
		return res, err
	}
	return s.updateDiscovery(tx, e, h, in)
}

// updateDiscovery applica le modifiche della scheda e dei caricamenti, con gli stessi controlli sulla scrittura.
func (s *Server) updateDiscovery(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (*editResult, error) {
	ctx, id := e.ctx, h.ID
	if h.Archived && in.Action != "restore" && in.Action != "revoke" {
		return nil, engine.ErrForbidden
	}
	if err := e.require(tx, h, requiredAccess(in.Action)); err != nil {
		return nil, err
	}
	touched := true
	result := editResult{ID: id}
	var err error
	var meta editAudit
	switch in.Action {
	case "archive", "restore":
		err = dsc.SetArchived(ctx, tx, id, in.Action == "archive")
	case "intent":
		err = editIntent(tx, e, h, &in.Intent)
	case "invite", "revoke":
		err = s.discoveryAccess(tx, e, h, in, &meta)
	case "source":
		var dupe *editResult
		dupe, touched, err = editSource(tx, e, h, &in, &result)
		if dupe != nil {
			return dupe, nil
		}
	case "note":
		err = s.editNote(tx, e, h, &in, &result)
	case "publish", "transfer", "project":
		if !in.Consent || e.off["demand"] {
			return nil, engine.ErrForbidden
		}
		err = s.discoveryHandOver(tx, e, h, in, &result)
	default:
		var handled bool
		handled, err = s.editNotebook(tx, e, h, &in, &result)
		if !handled {
			return nil, engine.ErrNotFound
		}
	}
	if err != nil {
		return nil, err
	}
	return &result, s.finishDiscoveryEdit(tx, e, h, in, touched, &meta)
}

// finishDiscoveryEdit aggiorna la data di modifica, completa i dati del registro e scrive la traccia dopo l'azione.
func (s *Server) finishDiscoveryEdit(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, touched bool, meta *editAudit) error {
	ctx, id := e.ctx, h.ID
	if touched {
		if err := dsc.Touch(ctx, tx, id); err != nil {
			return err
		}
	}
	if slices.Contains(entryActions, in.Action) {
		meta.Entry = in.ID
		meta.Version = in.Version + 1
	}
	return e.auditDiscovery(tx, id, in.Action, *meta)
}

// discoveryReadOnlyAction risponde alle azioni che non richiedono diritti di scrittura; handled dice se l'azione era una di queste.
func (s *Server) discoveryReadOnlyAction(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (res any, handled bool, err error) {
	ctx, id := e.ctx, h.ID
	if in.Action == "seen" {
		if err := dsc.RecordAdminRead(ctx, tx, e.actor, h, "discovery"); err != nil {
			return nil, true, err
		}
		err := dsc.MarkRead(ctx, tx, id, h.Rev)
		return actionResponse{OK: err == nil}, true, err
	}
	if in.Action == "talk_drop" {
		err := dropDraft(tx, e, id, in.Talk)
		return actionResponse{OK: err == nil}, true, err
	}
	if in.Action == "context" {
		res, err = s.discoveryContext(tx, e, h, in)
		return res, true, err
	}
	if in.Action == "preview" {
		res, err = s.discoveryPreview(tx, e, h, in)
		return res, true, err
	}
	return nil, false, nil
}

// Un'intervista può essere creata prima di averne il testo.
func validSource(in *discoveryRequest) bool {
	if !dsc.Valid(in.Title, 240) || !slices.Contains([]string{"interview", "note", "document", "minutes"}, in.Kind) {
		return false
	}
	return (in.Kind == "interview" && in.Text == "") || dsc.Valid(in.Text, maxSourceText)
}

// editSource salva una nuova versione di una fonte; dupe è valorizzato se lo stesso testo esiste già e non si scrive nulla.
func editSource(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest, result *editResult) (dupe *editResult, touched bool, err error) {
	ctx, id := e.ctx, h.ID
	if !validSource(in) {
		return nil, true, engine.InvalidValue("source", "Verifica titolo e contenuto della fonte.")
	}
	if !in.Private && !in.Consent {
		return nil, true, engine.ErrForbidden
	}
	if err := checkSourceIdentity(tx, e, h, in); err != nil {
		return nil, true, err
	}
	hash := dsc.Hash(strings.Join(strings.Fields(in.Text), " "))
	var dupID string
	err = pgx.ErrNoRows
	if in.Text != "" {
		dupID, err = dsc.DuplicateSource(ctx, tx, id, hash, in.Private)
	}
	// Lo stesso testo con un titolo nuovo è una correzione della fonte, non un doppione.
	if err == nil && dupID == in.ID && in.Version > 0 {
		err = pgx.ErrNoRows
	}
	if err == nil {
		return &editResult{ID: dupID, Duplicate: true}, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, true, err
	}
	err = dsc.InsertSource(ctx, tx, id, in.ID, in.Version+1, in.Title, in.Kind, in.Text, hash, in.Private)
	result.ID = in.ID
	if err == nil && in.Version == 0 {
		err = describeSource(tx, e, h, in)
	}
	return nil, !in.Private, err
}

func checkSourceIdentity(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest) error {
	ctx, id := e.ctx, h.ID
	if in.ID == "" {
		in.ID = db.NewID()
		if in.Version != 0 {
			return engine.ErrConflict
		}
	} else {
		if !engine.IsUUID(in.ID) {
			return engine.ErrNotFound
		}
		ok, err := dsc.SourceIsCurrent(ctx, tx, id, in.ID, in.Version, in.Private, e.admin)
		if err != nil {
			return err
		}
		if !ok {
			return engine.ErrConflict
		}
		if e.admin {
			if err := writableSource(tx, e, h, in.ID, false); err != nil {
				return err
			}
		}
		if err := notFromCode(tx, e, id, in.ID); err != nil {
			return err
		}
	}
	return nil
}

// editNote salva una nuova versione di una bozza di richiesta dopo aver verificato identità, versione, applicazioni ed evidenze citate.
func (s *Server) editNote(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest, result *editResult) error {
	ctx, id := e.ctx, h.ID
	if !in.Content.Valid(in.Kind) {
		return engine.InvalidValue("content", "Verifica testo, date, requisiti e titoli delle attività.")
	}
	if in.Content.Confirmed {
		if err := e.require(tx, h, publishesDiscovery); err != nil {
			return err
		}
	}
	if err := checkNoteIdentity(tx, e, h, in); err != nil {
		return err
	}
	if err := s.checkNoteReferences(tx, e, id, in); err != nil {
		return err
	}
	err := dsc.InsertNote(ctx, tx, id, in.ID, in.Version+1, in.Kind, in.Content)
	result.ID = in.ID
	return err
}

// checkNoteIdentity assegna l'identificativo di una bozza nuova o controlla versione e conferma di una esistente.
func checkNoteIdentity(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest) error {
	ctx, id := e.ctx, h.ID
	if in.ID == "" {
		if in.Version != 0 {
			return engine.ErrConflict
		}
		in.ID = db.NewID()
		return nil
	}
	if !engine.IsUUID(in.ID) {
		return engine.ErrNotFound
	}
	v, confirmed, err := dsc.LatestNoteState(ctx, tx, id, in.ID, in.Kind)
	if err != nil {
		return err
	}
	if v != in.Version {
		return engine.ErrConflict
	}
	if confirmed && !in.Content.Confirmed {
		return e.require(tx, h, publishesDiscovery)
	}
	return nil
}

// checkNoteReferences verifica che le applicazioni e le fonti citate dalla bozza esistano e siano visibili a chi scrive.
func (s *Server) checkNoteReferences(tx pgx.Tx, e *discoveryEnv, id string, in *discoveryRequest) error {
	ctx := e.ctx
	for _, task := range in.Content.Tasks {
		if task.App == "" {
			continue
		}
		if e.off["architecture"] || !e.actor.Has("element.read") {
			return engine.ErrForbidden
		}
		app, x := s.Engine.Get(ctx, tx, e.actor, task.App)
		if x != nil || app.TypeKey != "application" || app.Key != task.App || app.StateCategory == "cancelled" {
			return engine.ErrNotFound
		}
	}
	for _, ref := range in.Content.Evidence {
		ok, err := dsc.PublicSourceExists(ctx, tx, id, ref)
		if err != nil {
			return err
		}
		if !ok {
			return engine.ErrForbidden
		}
	}
	return nil
}

// discoveryHandOver pubblica le proposte come richieste oppure trasferisce il contenuto in un progetto, e lo scrive nell'esito.
func (s *Server) discoveryHandOver(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, result *editResult) (err error) {
	if in.Action == "publish" {
		var requests []string
		requests, err = s.publishDiscovery(tx, e, h, in)
		result.Requests = &requests
		return err
	}
	var project string
	project, err = s.transferDiscovery(tx, e, h, in)
	result.Project = &project
	return err
}

func (s *Server) discoveryContext(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest) (any, error) {
	if !dsc.Valid(in.Text, 5000) {
		return nil, engine.InvalidValue("q", "Indica cosa cercare.")
	}
	switch in.Kind {
	case "reach":
		return s.previewReach(tx, e, in.Selected)
	case "knowledge":
		if e.off["knowledge"] || !dsc.Valid(in.Title, 80) {
			return nil, engine.ErrForbidden
		}
		hits, _, err := s.Knowledge.Search(e.ctx, tx, e.actor, in.Title, in.Text)
		if err != nil {
			return nil, err
		}
		if len(hits) > 8 {
			hits = hits[:8]
		}
		return knowledgeHits{Hits: hits}, nil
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
			// Non mostrare il nome di una capacità o dipendenza senza verificarne la visibilità.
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
		return applicationMatches{Matches: visible}, nil
	}
	return nil, fmt.Errorf("%w", engine.ErrNotFound)
}

// discoveryAccess dà o toglie un incarico sulla Discovery: chi lo tiene, il livello, il motivo e le date
// finiscono nel registro come per gli altri incarichi.
func (s *Server) discoveryAccess(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, meta *editAudit) error {
	holder := dsc.Holder{Member: in.Member, Group: in.Group, Unit: in.HolderUnit}
	payload := assignmentAudit{DiscoveryID: h.ID, Reason: strings.TrimSpace(in.Reason)}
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
			payload.RoleID = gone.RoleID
			meta.Assignment = in.ID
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
		until := in.Until
		payload.RoleID, payload.Until, payload.Origin = granted.RoleID, &until, "manual"
		meta.Access, meta.Assignment = in.Access, granted.ID
		if err = e.assignmentRecord(tx, "assignment.create", granted.ID, holder, payload); err != nil {
			return err
		}
	}
	meta.Holder = &holderAudit{Member: holder.Member, Group: holder.Group, Unit: holder.Unit}
	meta.Reason = payload.Reason
	return nil
}

func (e *discoveryEnv) assignmentRecord(tx pgx.Tx, action, id string, h dsc.Holder, payload assignmentAudit) error {
	payload.MemberID, payload.GroupID, payload.HolderUnitID = h.Member, h.Group, h.Unit
	return audit.AppendPayload(e.ctx, tx, audit.Event{ActorAccountID: e.actor.AccountID, ActorMemberID: e.actor.MemberID, IP: e.actor.IP,
		Action: action, EntityType: "role_assignment", EntityID: id}, payload)
}
