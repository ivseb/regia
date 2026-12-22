package engine

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"
)

// OrgRecipientNames dà i nomi dei destinatari di un tipo (per id, o per chiave se è un ruolo).
func OrgRecipientNames(ctx context.Context, tx pgx.Tx, kind string, ids []string) (map[string]string, error) {
	q := elementsql.New(tx)
	out := map[string]string{}
	switch kind {
	case OrgToGroup:
		rows, err := q.NameGroups(ctx, ids)
		for _, r := range rows {
			out[r.ID] = r.Name
		}
		return out, err
	case OrgToMember:
		rows, err := q.NameMembers(ctx, ids)
		for _, r := range rows {
			out[r.ID] = r.Name
		}
		return out, err
	case OrgToBody:
		rows, err := q.NameBodies(ctx, ids)
		for _, r := range rows {
			out[r.ID] = r.Name
		}
		return out, err
	}
	rows, err := q.NameObjectRoles(ctx, ids)
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, err
}

// OrgRuleView è la regola com'è nel registro: tutti i campi, senza i nomi (nel registro solo identificativi).
type OrgRuleView struct {
	Event      string         `json:"event"`
	Stage      string         `json:"stage"`
	When       string         `json:"when"`
	Recipients []OrgRecipient `json:"recipients"`
	Email      bool           `json:"email"`
	Message    string         `json:"message"`
	Enabled    bool           `json:"enabled"`
}

// OrgRuleAudit è il contenuto del registro di una regola: prima e dopo.
type OrgRuleAudit struct {
	Key       string       `json:"key"`
	ProcessID string       `json:"process_id"`
	Before    *OrgRuleView `json:"before"`
	After     *OrgRuleView `json:"after"`
}

// OrgNoticePayload sono i dati dell'avviso dell'organizzazione per chi lo legge.
type OrgNoticePayload struct {
	Event   string `json:"event"`
	Stage   string `json:"stage"`
	Process string `json:"process"`
	RuleID  string `json:"rule_id"`
	Message string `json:"message"`
}

func (r *OrgRule) auditView() *OrgRuleView {
	rec := make([]OrgRecipient, len(r.Recipients))
	for i, c := range r.Recipients {
		rec[i] = OrgRecipient{Kind: c.Kind, ID: c.ID, Key: c.Key}
	}
	return &OrgRuleView{Event: r.Event, Stage: r.Stage, When: r.When, Recipients: rec, Email: r.Email, Message: r.Message, Enabled: r.Enabled}
}

// CheckOrgRecipient ripulisce un destinatario e controlla che esista; arg è l'id (o la chiave del ruolo).
func CheckOrgRecipient(ctx context.Context, tx pgx.Tx, r OrgRecipient) (OrgRecipient, string, error) {
	c := OrgRecipient{Kind: r.Kind}
	switch r.Kind {
	case OrgToGroup, OrgToMember, OrgToBody:
		c.ID = strings.ToLower(strings.TrimSpace(r.ID))
	case OrgToRole:
		c.Key = strings.TrimSpace(r.Key)
	default:
		return c, "", InvalidParams("validation.org_notices.recipient_kind", "recipients", nil, "tipo di destinatario non valido: %q", r.Kind)
	}
	arg := c.ID
	if r.Kind == OrgToRole {
		arg = c.Key
	} else if !ReUUID.MatchString(c.ID) {
		return c, "", InvalidParams("validation.org_notices.recipient_unknown", "recipients", map[string]any{"kind": r.Kind}, "destinatario inesistente")
	}
	q := elementsql.New(tx)
	var ok bool
	var err error
	switch r.Kind {
	case OrgToGroup:
		ok, err = q.GroupIDExists(ctx, arg)
	case OrgToMember:
		ok, err = q.ActiveMemberExists(ctx, arg)
	case OrgToBody:
		ok, err = q.ActiveBodyExists(ctx, arg)
	default:
		ok, err = q.ObjectRoleKeyExists(ctx, arg)
	}
	if err != nil {
		return c, "", err
	}
	if !ok {
		return c, "", InvalidParams("validation.org_notices.recipient_unknown", "recipients", map[string]any{"kind": r.Kind}, "destinatario inesistente")
	}
	return c, arg, nil
}

// DecodeRecipients legge i destinatari salvati; una colonna vuota è un elenco vuoto, mai nil.
func DecodeRecipients(raw []byte) ([]OrgRecipient, error) {
	out := []OrgRecipient{}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []OrgRecipient{}
	}
	return out, nil
}
