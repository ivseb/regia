package admin

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/idpsql"
	"regia/internal/platform/auth"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

// La prova dell'accesso aziendale: chi amministra entra con l'IdP e vede quali gruppi Regia riconosce, senza che
// cambino la sua sessione o i suoi gruppi. Del token si tengono solo i campi che possono contenere gruppi.

// GroupsTest è l'ultima prova, come la vede chi l'ha fatta.
type GroupsTest struct {
	At time.Time `json:"at"`
	// Problem: perché l'accesso di prova non è riuscito; vuoto = riuscito.
	Problem string `json:"problem"`
	GroupsTestResult
}

// GroupsTestResult dice che cosa si legge con le impostazioni del momento e quali altri campi si potrebbero usare.
type GroupsTestResult struct {
	Account    string                `json:"account"`
	Claim      string                `json:"claim"`
	Separator  string                `json:"separator"`
	Status     auth.ClaimStatus      `json:"status"`
	Groups     []string              `json:"groups"`
	Candidates []auth.ClaimCandidate `json:"candidates"`
}

const (
	maxTestCandidates = 12
	maxTestValues     = 30
)

func firstValues(v []string) []string {
	if len(v) > maxTestValues {
		return v[:maxTestValues]
	}
	return v
}

func groupsTestResult(set IdPSettings, id *auth.Identity) GroupsTestResult {
	out := GroupsTestResult{Claim: set.GroupsClaim, Separator: set.GroupsSeparator, Groups: []string{}, Candidates: []auth.ClaimCandidate{}}
	if id == nil {
		return out
	}
	out.Account = clip.Runes(id.Email, 200)
	groups, status := id.Groups(set.groupsSpec())
	out.Status = status
	if len(groups) > 0 {
		out.Groups = firstValues(groups)
	}
	for _, c := range id.GroupCandidates() {
		if len(out.Candidates) == maxTestCandidates {
			break
		}
		c.Values = firstValues(c.Values)
		out.Candidates = append(out.Candidates, c)
	}
	return out
}

// SaveGroupsTest registra l'esito della prova di memberID; con problem l'accesso non è riuscito e id manca.
func (s *Service) SaveGroupsTest(ctx context.Context, tenantID, memberID string, id *auth.Identity, problem string) error {
	return s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		set, err := readSettings(ctx, tx)
		if err != nil {
			return err
		}
		result, err := json.Marshal(groupsTestResult(set, id))
		if err != nil {
			return err
		}
		return idpsql.New(tx).SaveGroupsTest(ctx, idpsql.SaveGroupsTestParams{MemberID: memberID, Problem: problem, Result: result})
	})
}

// LastGroupsTest restituisce la prova fatta da memberID nell'ultima ora, o nil.
func (s *Service) LastGroupsTest(ctx context.Context, tenantID, memberID string) (*GroupsTest, error) {
	var out *GroupsTest
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		r, err := idpsql.New(tx).LastGroupsTest(ctx, memberID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out = &GroupsTest{At: r.At, Problem: r.Problem}
		return json.Unmarshal(r.Result, &out.GroupsTestResult)
	})
	return out, err
}
