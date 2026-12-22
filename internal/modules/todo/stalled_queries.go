package todo

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/todo/internal/todosql"
	"regia/internal/platform/sqlval"
)

// JoinNames unisce i nomi in un elenco separato da virgole e spazio, per le voci di «Da fare» che citano più
// persone.
func JoinNames(n []string) string {
	s := ""
	for i, x := range n {
		if i > 0 {
			s += ", "
		}
		s += x
	}
	return s
}

// GroupCycles: i cicli di test aperti con casi ancora da eseguire assegnati ai colleghi dei miei gruppi o a
// nessuno, quando nessuno è assegnato a me (altrimenti il ciclo è già tra i miei casi). Per chi esegue i test: ha il
// ruolo «Tester», oppure gliene hanno già assegnato uno.
func GroupCycles(ctx context.Context, tx pgx.Tx, actor engine.Actor, mine []string) ([]Item, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := todosql.New(tx).GroupCycles(ctx, todosql.GroupCyclesParams{MemberID: actor.MemberID, Mine: mine})
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, r := range rows {
		out = append(out, Item{Kind: "test_cycle", ID: r.ID, Title: r.Name, ContextID: r.ID, Note: strconv.Itoa(int(r.OpenItems)), Assignee: JoinNames(r.Assignees)})
	}
	return out, nil
}

// StalledGate è il cancello di fase che si può chiedere, con il progetto a cui appartiene.
type StalledGate struct {
	Item      Item
	ProjectID string
}

// StalledGates legge i cancelli della fase corrente che si possono chiedere e non sono stati chiesti, sui progetti
// di cui il membro è project manager. Vale solo se il progetto è fermo davvero: il lavoro della fase è finito
// e i documenti richiesti sono approvati (una fase a metà non è «ferma»), oppure il cancello è stato respinto.
// La nota «to_ask» le distingue dalle approvazioni aperte; State è la fase.
func StalledGates(ctx context.Context, tx pgx.Tx, memberID string) ([]StalledGate, error) {
	rows, err := todosql.New(tx).StalledGates(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := []StalledGate{}
	for _, r := range rows {
		ref := sqlval.Deref(r.Ref)
		out = append(out, StalledGate{
			Item:      Item{Kind: "project_stalled", ID: r.ID, Key: ref, Title: r.Title, Context: r.Title, ContextKey: ref, State: r.Phase, Note: "to_ask"},
			ProjectID: r.ProjectID,
		})
	}
	return out, nil
}

// PlannedReleaseCounts conta i rilasci pianificati e, tra questi, quelli con la data prevista già passata.
func PlannedReleaseCounts(ctx context.Context, tx pgx.Tx) (planned, late int, err error) {
	counts, err := todosql.New(tx).PlannedReleaseCounts(ctx)
	return int(counts.Planned), int(counts.Late), err
}

// BornEpic è un epic nato da un work package, con la board su cui sta.
type BornEpic struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Board string `json:"board"`
}

// BornEpics legge gli epic indicati con la board su cui stanno, i più recenti per primi, escludendo
// quelli riservati che chi legge non può vedere.
func BornEpics(ctx context.Context, tx pgx.Tx, ids []string) ([]BornEpic, error) {
	rows, err := todosql.New(tx).BornEpics(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]BornEpic, len(rows))
	for i, r := range rows {
		out[i] = BornEpic{Key: sqlval.Deref(r.Ref), Title: r.Title, Board: r.Board}
	}
	return out, nil
}
