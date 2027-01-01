package change

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/modules/projects/numbers"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/clip"
	"regia/internal/platform/i18n"
)

// Una parte che sta nella baseline è un impegno: toglierla riduce il lavoro approvato, quindi si chiede e non si fa. La
// parte resta nel piano, segnata, finché chi firma le variazioni decide: con il sì esce, con il no resta.

// AskRemoval chiede di togliere una voce della baseline e restituisce la variazione che lo chiede. Vuoto se non c'è niente
// da chiedere: la voce non è un impegno, oppure nell'organizzazione nessuna regola dice chi firma le variazioni, e allora
// la toglie chi pianifica.
func (s *Service) AskRemoval(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, projectID string) (string, error) {
	q := changesql.New(tx)
	if has, err := q.HasBaseline(ctx, projectID); err != nil || !has {
		return "", err
	}
	if err := q.LockProject(ctx, projectID); err != nil {
		return "", err
	}
	proj, err := s.Eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return "", err
	}
	p, err := s.LoadPlan(ctx, tx, proj)
	if err != nil {
		return "", err
	}
	if !numbers.Committed(p, el.ID) {
		return "", nil
	}
	removals, err := s.replaceOpenRemovals(ctx, tx, actor, el, projectID)
	if err != nil {
		return "", err
	}
	rest := without(p, removals)
	n := numbers.ComputeNumbers(rest, plan.Today())
	devs := DeviationsOf(rest, &n)
	cur, err := s.BudgetSnapshot(ctx, tx, rest)
	if err != nil {
		return "", err
	}
	if d := BudgetDeviation(rest, cur); d != nil {
		devs = append(devs, *d)
	}
	id, err := s.newChangeRequest(ctx, tx, actor, proj, rest, "tolerance", "", "", devs, crAsk{Removals: removals})
	if err != nil {
		return "", err
	}
	row, err := q.ChangeScope(ctx, id)
	if err != nil {
		return "", err
	}
	if row.Status == "draft" && slices.Contains(nobodySigns, row.BlockedCode) {
		return "", q.SetRemovals(ctx, changesql.SetRemovalsParams{ElementID: id, Removals: []string{}})
	}
	return row.Key, nil
}

// nobodySigns sono i motivi per cui una variazione non può avere una firma: l'organizzazione non ne ha prevista una.
var nobodySigns = []string{"validation.projects.no_approvals", "validation.projects.cr_no_policy"}

// replaceOpenRemovals dice quali voci chiede di togliere la nuova variazione. Se ne era già aperta una nata dal piano la
// ritira e ne riprende le voci, così chi toglie più parti di seguito chiede una firma sola; una variazione scritta a mano
// chiede anche altro e non si tocca.
func (s *Service) replaceOpenRemovals(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, projectID string) ([]string, error) {
	open, err := changesql.New(tx).OpenChange(ctx, projectID)
	if err != nil || len(open) == 0 {
		return []string{el.ID}, err
	}
	cr := open[0]
	if slices.Contains(cr.Removals, el.ID) {
		return nil, engine.InvalidParams("validation.projects.removal_asked", "item", i18n.P{"key": cr.Key},
			"%s chiede già di togliere questa voce: aspetta la decisione", cr.Key)
	}
	if cr.Origin != "tolerance" {
		return nil, engine.InvalidParams("validation.projects.removal_change_open", "item", i18n.P{"key": cr.Key},
			"il progetto ha già una variazione aperta (%s): aspetta la decisione o ritirala, poi togli la voce", cr.Key)
	}
	if _, err := s.WithdrawChangeRequest(ctx, tx, core.SysActor(actor), cr.ID); err != nil {
		return nil, err
	}
	return append(slices.Clone(cr.Removals), el.ID), nil
}

// without è il piano senza le voci date e le loro attività, che escono con loro.
func without(p *core.Plan, ids []string) *core.Plan {
	out := *p
	out.Items = slices.DeleteFunc(slices.Clone(p.Items), func(it core.Item) bool {
		return slices.Contains(ids, it.ID) || (it.Kind == core.TypeActivity && it.ParentID != nil && slices.Contains(ids, *it.ParentID))
	})
	return &out
}

// applyScope porta nel piano la decisione sul perimetro. Con il sì escono le voci che la variazione chiedeva di togliere;
// con il no tornano nella fase di prima quelle che chi pianifica aveva già annullato dal loro processo.
func (s *Service) applyScope(ctx context.Context, tx pgx.Tx, actor engine.Actor, crID, projectID, status string) error {
	q := changesql.New(tx)
	row, err := q.ChangeScope(ctx, crID)
	if err != nil {
		return err
	}
	var devs []Deviation
	if err := json.Unmarshal(row.Deviations, &devs); err != nil {
		return err
	}
	items, err := q.ScopeItems(ctx, changesql.ScopeItemsParams{ProjectID: projectID, Ids: scopeIDs(devs)})
	if err != nil {
		return err
	}
	for _, it := range items {
		asked := slices.Contains(row.Removals, it.ID)
		removed := slices.ContainsFunc(devs, func(d Deviation) bool { return d.Kind == DevScopeRemoved && d.ItemID == it.ID })
		switch {
		case it.Deleted:
		case status == "approved" && asked:
			if err := plan.RemoveItem(ctx, tx, actor, projectID, core.Ref{ID: it.ID, Key: it.Key}, it.TypeKey); err != nil {
				return err
			}
		case status == "rejected" && removed && !asked && it.Category == "cancelled" && it.PreviousState != "":
			if err := plan.ForceState(ctx, tx, it.ID, it.TypeKey, it.PreviousState); err != nil {
				return err
			}
		}
	}
	return s.tellScope(ctx, tx, actor, projectID, row.Key, "scope_"+status, devs, items)
}

func scopeIDs(devs []Deviation) []string {
	ids := []string{}
	for _, d := range devs {
		if d.Kind == DevScopeAdded || d.Kind == DevScopeRemoved {
			ids = append(ids, d.ItemID)
		}
	}
	return ids
}

// scopeNotice dice a chi segue la richiesta che cosa entra e che cosa esce dal progetto.
type scopeNotice struct {
	Event         string `json:"event"`
	Project       string `json:"project"`
	ChangeRequest string `json:"change_request"`
	Removed       string `json:"removed,omitempty"`
	Added         string `json:"added,omitempty"`
}

// tellScope avvisa chi segue le richieste del progetto: il perimetro che cambia è ciò che avevano chiesto.
func (s *Service) tellScope(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, crKey, event string, devs []Deviation, items []changesql.ScopeItemsRow) error {
	removed, added := scopeNames(devs, items)
	if removed == "" && added == "" {
		return nil
	}
	proj, err := s.Eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return err
	}
	requests, err := changesql.New(tx).RequestsOfProject(ctx, projectID)
	if err != nil {
		return err
	}
	for _, id := range requests {
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindProject, ElementID: id, ActorID: actor.MemberID, Followers: true},
			scopeNotice{Event: event, Project: proj.Title, ChangeRequest: crKey, Removed: removed, Added: added}); err != nil {
			return err
		}
	}
	return nil
}

// tellAsked avvisa che una variazione del perimetro aspetta la firma; se è già decisa l'avviso l'ha dato la decisione.
func (s *Service) tellAsked(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, crID string, devs []Deviation) error {
	ids := scopeIDs(devs)
	if len(ids) == 0 {
		return nil
	}
	q := changesql.New(tx)
	row, err := q.ChangeScope(ctx, crID)
	if err != nil || row.Status != "pending" {
		return err
	}
	items, err := q.ScopeItems(ctx, changesql.ScopeItemsParams{ProjectID: projectID, Ids: ids})
	if err != nil {
		return err
	}
	return s.tellScope(ctx, tx, actor, projectID, row.Key, "scope_asked", devs, items)
}

// maxScopeNames: quante voci si nominano in una riga; le altre si contano.
const maxScopeNames = 3

// scopeNames elenca i titoli delle voci tolte e di quelle aggiunte. Una voce più riservata del progetto si conta soltanto.
func scopeNames(devs []Deviation, items []changesql.ScopeItemsRow) (removed, added string) {
	titles := map[string]string{}
	for _, it := range items {
		titles[it.ID] = it.Title
	}
	list := func(kind string) string {
		var names []string
		rest := 0
		for _, d := range devs {
			if d.Kind != kind {
				continue
			}
			if t := titles[d.ItemID]; t != "" && len(names) < maxScopeNames {
				names = append(names, "«"+clip.Ellipsis(t, 80)+"»")
			} else {
				rest++
			}
		}
		out := strings.Join(names, ", ")
		if rest > 0 {
			out = strings.TrimPrefix(out+" +"+strconv.Itoa(rest), " ")
		}
		return out
	}
	return list(DevScopeRemoved), list(DevScopeAdded)
}

// namedScope completa il titolo della variazione del perimetro con ciò che esce e ciò che entra, così chi firma lo legge
// già nell'elenco.
func namedScope(ctx context.Context, tx pgx.Tx, projectID, title string, devs []Deviation) (string, error) {
	items, err := changesql.New(tx).ScopeItems(ctx, changesql.ScopeItemsParams{ProjectID: projectID, Ids: scopeIDs(devs)})
	if err != nil {
		return "", err
	}
	var parts []string
	removed, added := scopeNames(devs, items)
	if removed != "" {
		parts = append(parts, "si toglie "+removed)
	}
	if added != "" {
		parts = append(parts, "si aggiunge "+added)
	}
	if len(parts) == 0 {
		return title, nil
	}
	return title + ": " + strings.Join(parts, ", "), nil
}
