package notify

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
)

// Avvisi della prima ondata di correzioni di usabilità:
//   - il passaggio di fase porta il commento di chi l'ha fatto (chi segue la richiesta legge il perché
//     senza aprirla; serve anche al portale, che lo mostra al richiedente);
//   - il ritiro di una richiesta di approvazione avvisa chi doveva decidere;
//   - il sollecito e la scadenza delle approvazioni ferme.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.phase.comment":   {It: "{key} è passata da {from} a {to}: «{comment}»", En: "{key} moved from {from} to {to}: “{comment}”"},
		"notify.phase.withdrawn": {It: "{actor} ha ritirato la richiesta di approvazione di {key}, che torna da {from} a {to}: «{comment}»", En: "{actor} withdrew the approval request of {key}, which goes back from {from} to {to}: “{comment}”"},

		"notify.approval.withdrawn":         {It: "{actor} ha ritirato la richiesta di approvazione di {key} (fase {stage}): «{reason}». Non serve più la tua decisione", En: "{actor} withdrew the approval request of {key} (phase {stage}): “{reason}”. Your decision is no longer needed"},
		"notify.approval.by_admin_approved": {It: "{actor} ha approvato d'ufficio, da amministratore, il passo di {key} che aspettava la tua decisione (fase {stage}): «{reason}»", En: "{actor} approved, as administrator, the step of {key} that was waiting for your decision (phase {stage}): “{reason}”"},
		"notify.approval.by_admin_rejected": {It: "{actor} ha respinto d'ufficio, da amministratore, {key} che aspettava la tua decisione (fase {stage}): «{reason}»", En: "{actor} rejected, as administrator, {key} that was waiting for your decision (phase {stage}): “{reason}”"},
		"notify.approval.by_admin_deferred": {It: "{actor} ha rinviato d'ufficio, da amministratore, {key} che aspettava la tua decisione (fase {stage}): «{reason}»", En: "{actor} deferred, as administrator, {key} that was waiting for your decision (phase {stage}): “{reason}”"},
		"notify.approval.reminder":          {It: "{actor} sollecita la tua decisione su {key} (fase {stage})", En: "{actor} is asking for your decision on {key} (phase {stage})"},
		"notify.approval.overdue":           {It: "Approvazione scaduta: {key} (fase {stage}) aspettava la tua decisione entro il {due}", En: "Approval overdue: {key} (phase {stage}) needed your decision by {due}"},
		"notify.approval.escalation":        {It: "Approvazione ferma oltre la scadenza: {key} (fase {stage}), attesa da {waiting}. Puoi sollecitare o riassegnare il passo", En: "Approval stuck past its deadline: {key} (phase {stage}), waiting for {waiting}. You can send a reminder or reassign the step"},
	})
}

// withPhaseComment aggiunge al payload di un cambio di fase il commento di chi l'ha fatto, se chi
// chiama non l'ha già messo: lo legge dalla storia, scritta nella stessa transazione prima dell'avviso.
func withPhaseComment(ctx context.Context, tx pgx.Tx, elementID string, payload map[string]any) (map[string]any, error) {
	if c, ok := payload["comment"].(string); ok && c != "" {
		return payload, nil
	}
	to, _ := payload["to"].(string)
	if to == "" {
		return payload, nil
	}
	var comment string
	err := tx.QueryRow(ctx, `select coalesce(a.added->>'comment', '') from activities a
		where a.element_id = $1 and a.kind = 'state' and lower(a.added->>'name') = lower($2)
		  and a.created_at = now()
		order by a.id desc limit 1`, elementID, to).Scan(&comment)
	if err == pgx.ErrNoRows || comment == "" {
		return payload, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(payload)+1)
	for k, v := range payload {
		out[k] = v
	}
	out["comment"] = comment
	return out, nil
}

// describePhase sceglie il testo del cambio di fase: semplice, con il commento o di ritiro.
func describePhase(lang string, it Item, p i18n.P) string {
	c, _ := it.Payload["comment"].(string)
	if w, _ := it.Payload["withdrawn"].(bool); w {
		return i18n.T(lang, "notify.phase.withdrawn", p)
	}
	if c != "" {
		return i18n.T(lang, "notify.phase.comment", p)
	}
	return i18n.T(lang, "notify.phase", p)
}
