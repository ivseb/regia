package governance

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
)

// «Riunisci questi organi»: un modello d'avvio applicato accanto a organi che c'erano
// già lascia due organi dello stesso tipo («CAB» e «Comitato modifiche (CAB)»). Riunirli sposta nel primo tutto ciò
// che era del secondo, poi archivia il secondo: membri e gruppi, sedute e finestre (con le loro prenotazioni),
// proposte, passi di approvazione ancora aperti e le regole di «Chi approva» che lo nominano. Con Preview si
// vede cosa si sposta senza toccare niente.

// MergeResult dice cosa si sposta (o cosa si è spostato).
type MergeResult struct {
	From         string `json:"from"`
	Into         string `json:"into"`
	Members      int    `json:"members"` // membri che entrano nell'organo scelto (quelli già presenti non contano)
	Groups       int    `json:"groups"`
	Meetings     int    `json:"meetings"` // sedute e finestre, anche passate
	Bookings     int    `json:"bookings"` // prenotazioni sulle finestre future, che restano valide
	Proposals    int    `json:"proposals"`
	OpenSteps    int    `json:"open_steps"`              // passi di approvazione in attesa dell'organo
	Rules        int    `json:"rules"`                   // regole di «Chi approva» (politiche) che lo nominano
	Owners       int    `json:"owners"`                  // responsabili della configurazione dell'organo
	Secretary    bool   `json:"secretary"`               // l'organo scelto non aveva il segretario: prende quello dell'altro
	ChairInstead string `json:"chair_instead,omitempty"` // presidente dell'organo che si archivia: resta membro, non presiede
	Applied      bool   `json:"applied"`
}

// MergeBodies sposta tutto da `from` a `into` e archivia `from`. Serve chi può creare organi (governo del portafoglio
// o responsabile di tutta l'area); i due organi devono essere dello stesso tipo e non archiviati.
func (s *Service) MergeBodies(ctx context.Context, tx pgx.Tx, actor engine.Actor, from, into string, preview bool) (*MergeResult, error) {
	if err := requireAdmin(ctx, tx, actor); err != nil {
		return nil, err
	}
	if !engine.IsUUID(from) || !engine.IsUUID(into) {
		return nil, engine.ErrNotFound
	}
	if from == into {
		return nil, engine.InvalidCode("validation.governance.merge_same", "into", "scegli un altro organo in cui riunire questo")
	}
	q := govsql.New(tx)
	a, b, err := mergeLoadHeads(ctx, q, from, into)
	if err != nil {
		return nil, err
	}
	res := &MergeResult{From: a.Name, Into: b.Name}
	if err := mergeCounts(ctx, q, res, from, into); err != nil {
		return nil, err
	}
	res.Secretary = b.SecretaryID == nil && a.SecretaryID != nil
	if a.ChairID != nil && (b.ChairID == nil || *a.ChairID != *b.ChairID) && a.ChairName != nil {
		res.ChairInstead = *a.ChairName
	}
	if preview {
		return res, nil
	}
	if err := mergeApply(ctx, tx, q, actor, res, a, b, from, into); err != nil {
		return nil, err
	}
	res.Applied = true
	return res, nil
}

// mergeLoadHeads legge i due organi e verifica che si possano riunire: non archiviati e dello stesso tipo.
func mergeLoadHeads(ctx context.Context, q *govsql.Queries, from, into string) (govsql.MergeHeadRow, govsql.MergeHeadRow, error) {
	a, err := mergeHead(ctx, q, from)
	if err != nil {
		return a, a, err
	}
	b, err := mergeHead(ctx, q, into)
	if err != nil {
		return a, b, err
	}
	if a.Archived || b.Archived {
		return a, b, engine.InvalidCode("validation.governance.merge_archived", "into", "uno dei due organi è archiviato")
	}
	if a.Kind != b.Kind {
		return a, b, engine.InvalidCode("validation.governance.merge_kind", "into", "si riuniscono solo organi dello stesso tipo")
	}
	return a, b, nil
}

// mergeApply esegue lo spostamento e le scritture di registro; resta nella stessa transazione della riunione.
func mergeApply(ctx context.Context, tx pgx.Tx, q *govsql.Queries, actor engine.Actor, res *MergeResult, a, b govsql.MergeHeadRow, from, into string) error {
	if err := mergeMove(ctx, q, from, into); err != nil {
		return err
	}
	if res.Secretary {
		if err := q.MergeSecretary(ctx, govsql.MergeSecretaryParams{ID: into, SecretaryID: a.SecretaryID}); err != nil {
			return err
		}
	}
	if err := q.MergeArchive(ctx, govsql.MergeArchiveParams{ID: from, Note: "Riunito in «" + b.Name + "»."}); err != nil {
		return err
	}
	// Il presidente dell'organo scelto è sempre membro votante (come alla creazione).
	if err := q.MergeChairVoting(ctx, into); err != nil {
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.body.merge", EntityType: "governance_body", EntityID: into,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, mergeAudit{From: from, FromName: a.Name, IntoName: b.Name,
		Members: res.Members, Groups: res.Groups, Meetings: res.Meetings, Bookings: res.Bookings, Proposals: res.Proposals,
		OpenSteps: res.OpenSteps, Rules: res.Rules}); err != nil {
		return err
	}
	return nil
}

// mergeAudit è ciò che il registro conserva di una riunione di organi.
type mergeAudit struct {
	From      string `json:"from"`
	FromName  string `json:"from_name"`
	IntoName  string `json:"into_name"`
	Members   int    `json:"members"`
	Groups    int    `json:"groups"`
	Meetings  int    `json:"meetings"`
	Bookings  int    `json:"bookings"`
	Proposals int    `json:"proposals"`
	OpenSteps int    `json:"open_steps"`
	Rules     int    `json:"rules"`
}

func mergeHead(ctx context.Context, q *govsql.Queries, id string) (govsql.MergeHeadRow, error) {
	h, err := q.MergeHead(ctx, id)
	if err == pgx.ErrNoRows {
		return h, engine.ErrNotFound
	}
	return h, err
}

// mergeCounts misura cosa si sposta.
func mergeCounts(ctx context.Context, q *govsql.Queries, res *MergeResult, from, into string) error {
	var err error
	count := func(dst *int, n int32, e error) {
		if err == nil {
			*dst, err = int(n), e
		}
	}
	n, e := q.MergeCountMembers(ctx, govsql.MergeCountMembersParams{FromID: from, IntoID: into})
	count(&res.Members, n, e)
	n, e = q.MergeCountGroups(ctx, govsql.MergeCountGroupsParams{FromID: from, IntoID: into})
	count(&res.Groups, n, e)
	n, e = q.MergeCountMeetings(ctx, from)
	count(&res.Meetings, n, e)
	n, e = q.MergeCountBookings(ctx, from)
	count(&res.Bookings, n, e)
	n, e = q.MergeCountProposals(ctx, from)
	count(&res.Proposals, n, e)
	n, e = q.MergeCountOpenSteps(ctx, from)
	count(&res.OpenSteps, n, e)
	n, e = q.MergeCountRules(ctx, from)
	count(&res.Rules, n, e)
	n, e = q.MergeCountOwners(ctx, from)
	count(&res.Owners, n, e)
	return err
}

// mergeMove sposta ogni cosa dell'organo `from` in `into`, nell'ordine che i vincoli richiedono.
func mergeMove(ctx context.Context, q *govsql.Queries, from, into string) error {
	steps := []func() error{
		// Membri e gruppi: chi c'è già nell'organo scelto tiene il voto più ampio.
		func() error { return q.MergeMembers(ctx, govsql.MergeMembersParams{FromID: from, IntoID: into}) },
		func() error { return q.MergeDeleteMembers(ctx, from) },
		func() error { return q.MergeGroups(ctx, govsql.MergeGroupsParams{FromID: from, IntoID: into}) },
		func() error { return q.MergeDeleteGroups(ctx, from) },
		// Sedute, finestre, prenotazioni (seguono la seduta), proposte e passi di approvazione.
		func() error {
			return q.MergeMoveMeetings(ctx, govsql.MergeMoveMeetingsParams{FromID: from, IntoID: into})
		},
		func() error {
			return q.MergeMoveProposals(ctx, govsql.MergeMoveProposalsParams{FromID: from, IntoID: into})
		},
		func() error {
			return q.MergeMoveAssignees(ctx, govsql.MergeMoveAssigneesParams{FromID: from, IntoID: into})
		},
		func() error { return q.MergeMoveSteps(ctx, govsql.MergeMoveStepsParams{FromID: from, IntoID: into}) },
		// Responsabili della configurazione: quelli già titolari dell'organo scelto non si duplicano.
		func() error {
			return q.MergeDropDuplicateOwners(ctx, govsql.MergeDropDuplicateOwnersParams{FromID: from, IntoID: into})
		},
		func() error { return q.MergeMoveOwners(ctx, govsql.MergeMoveOwnersParams{FromID: from, IntoID: into}) },
		// Le regole di «Chi approva» (e le loro versioni passate) che nominavano l'organo nominano quello scelto.
		func() error {
			return q.MergeRenamePolicies(ctx, govsql.MergeRenamePoliciesParams{FromID: from, IntoID: into})
		},
		func() error {
			return q.MergeRenamePolicyVersions(ctx, govsql.MergeRenamePolicyVersionsParams{FromID: from, IntoID: into})
		},
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}
