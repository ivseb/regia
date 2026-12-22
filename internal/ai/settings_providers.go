package ai

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

func secretContext(id string) string { return "ai-provider:" + id }

func (s *Service) listProviders(ctx context.Context, tx pgx.Tx) ([]ProviderRow, error) {
	rows, err := aisql.New(tx).ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]ProviderRow, len(rows))
	for i, r := range rows {
		p := ProviderRow{ID: r.ID, Kind: r.Kind, Name: r.Name, BaseURL: r.BaseUrl, secret: r.SecretEnc, NoToolsModels: r.NoToolsModels,
			PriceInput: r.PriceInputUsd, PriceOutput: r.PriceOutputUsd, Region: r.Region, ProjectID: r.ProjectID,
			BillingPaused: r.BillingPaused, configuredAt: r.UpdatedAt}
		p.HasKey = len(p.secret) > 0
		p.Local = s.isLocal(p)
		if p.NoToolsModels == nil {
			p.NoToolsModels = []string{}
		}
		list[i] = p
	}
	return list, nil
}

// Providers elenca i fornitori del tenant (senza chiavi).
func (s *Service) Providers(ctx context.Context, tx pgx.Tx) ([]ProviderRow, error) {
	return s.listProviders(ctx, tx)
}

func (s *Service) provider(ctx context.Context, tx pgx.Tx, id string) (*ProviderRow, error) {
	list, err := s.listProviders(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, ErrNotFound
}

// isLocal: il fornitore è sulla rete interna o su questa macchina (i dati non escono).
func (s *Service) isLocal(p ProviderRow) bool {
	k, ok := s.kinds[p.Kind]
	if ok && !k.External {
		return true
	}
	if p.BaseURL == "" {
		return false
	}
	u, err := url.Parse(p.BaseURL)
	if err != nil {
		return false
	}
	return LocalHost(u.Hostname())
}

// LocalHost dice se un host è locale: localhost, nomi della rete di casa, indirizzi privati.
func LocalHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" {
		return true
	}
	for _, suf := range []string{".localhost", ".local", ".lan", ".internal", ".home.arpa"} {
		if strings.HasSuffix(h, suf) {
			return true
		}
	}
	if ip, err := netip.ParseAddr(h); err == nil {
		ip = ip.Unmap()
		return ip.IsLoopback() || ip.IsPrivate()
	}
	return false
}

// ProviderInput crea o modifica un fornitore. APIKey vuota = invariata (RemoveKey la toglie);
// lo stesso per le credenziali dei cloud: vuote = invariate.
type ProviderInput struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	APIKey    string `json:"api_key"`
	RemoveKey bool   `json:"remove_key"`
	// Region e ProjectID: regione (Bedrock, Vertex) e progetto Google Cloud (Vertex).
	Region    string `json:"region"`
	ProjectID string `json:"project_id"`
	// Credenziali AWS per Bedrock in alternativa alla chiave API di Bedrock (APIKey).
	AWSAccessKeyID     string `json:"aws_access_key_id"`
	AWSSecretAccessKey string `json:"aws_secret_access_key"`
	AWSSessionToken    string `json:"aws_session_token"`
	// ServiceAccountJSON è la chiave JSON del service account Google Cloud (Vertex).
	ServiceAccountJSON string   `json:"service_account_json"`
	NoToolsModels      []string `json:"no_tools_models"`
	PriceInput         *float64 `json:"price_input_usd"`
	PriceOutput        *float64 `json:"price_output_usd"`
	// secret è il segreto nuovo da cifrare (chiave o credenziali del cloud in JSON); vuoto =
	// invariato. Lo prepara cleanProvider.
	secret string
}

func (s *Service) cleanProvider(in *ProviderInput, prev *ProviderRow) (Kind, error) {
	if prev != nil {
		in.Kind = prev.Kind
	}
	k, ok := s.kinds[in.Kind]
	if !ok {
		return Kind{}, invalid("kind", "ai.kind_unknown", "tipo di fornitore non disponibile")
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		return k, invalid("name", "ai.name_required", "serve un nome (al massimo 80 caratteri)")
	}
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	switch {
	case k.NeedsURL || (k.OptionalURL && in.BaseURL != ""):
		base, err := s.normalizeURL(in.BaseURL, k.URLSuffix)
		if err != nil {
			return k, &Error{Status: 422, Code: "ai.base_url_invalid", Field: "base_url", Msg: err.Error()}
		}
		in.BaseURL = base
	default:
		in.BaseURL = ""
	}
	if err := cleanCloud(k, in, prev); err != nil {
		return k, err
	}
	if k.Cloud == "" {
		if err := cleanProviderKey(k, in, prev); err != nil {
			return k, err
		}
	}
	if err := cleanNoToolsModels(in); err != nil {
		return k, err
	}
	for _, p := range []*float64{in.PriceInput, in.PriceOutput} {
		if p != nil && (*p < 0 || *p > 10000) {
			return k, invalid("price_input_usd", "ai.price_range", "prezzo per milione di token tra 0 e 10000 dollari")
		}
	}
	return k, nil
}

// cleanProviderKey verifica la chiave del fornitore che non sta in un cloud e la tiene in secret.
func cleanProviderKey(k Kind, in *ProviderInput, prev *ProviderRow) error {
	in.Region, in.ProjectID = "", ""
	in.APIKey = strings.TrimSpace(in.APIKey)
	if len(in.APIKey) > 4000 || strings.ContainsAny(in.APIKey, " \n\r\t") {
		return invalid("api_key", "ai.key_invalid", "chiave non valida")
	}
	if k.NeedsKey && in.APIKey == "" && (prev == nil || !prev.HasKey || in.RemoveKey) {
		return invalid("api_key", "ai.key_required", "serve la chiave del fornitore")
	}
	in.secret = in.APIKey
	return nil
}

// cleanNoToolsModels toglie vuoti, troppo lunghi e doppioni dall'elenco dei modelli senza strumenti.
func cleanNoToolsModels(in *ProviderInput) error {
	var models []string
	for _, m := range in.NoToolsModels {
		m = strings.TrimSpace(m)
		if m != "" && utf8.RuneCountInString(m) <= 200 && !slices.Contains(models, m) {
			models = append(models, m)
		}
	}
	if len(models) > 100 {
		return invalid("no_tools_models", "ai.too_many_models", "al massimo 100 modelli")
	}
	if models == nil {
		models = []string{}
	}
	in.NoToolsModels = models
	return nil
}

// normalizeURL controlla l'indirizzo base con la politica di rete dei connettori; a un
// indirizzo senza percorso aggiunge suffix («/v1» per i compatibili OpenAI).
func (s *Service) normalizeURL(raw, suffix string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("serve l'indirizzo base del servizio (es. http://localhost:11434/v1)")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("indirizzo non valido: serve http:// o https:// con l'host")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("l'indirizzo non può contenere credenziali, parametri o frammenti")
	}
	if err := s.checkURLHost(u); err != nil {
		return "", err
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if u.Path == "" {
		u.Path = suffix
	}
	return u.String(), nil
}

// checkURLHost verifica l'host dell'indirizzo: interno solo se l'operatore lo consente, esterno solo in https.
func (s *Service) checkURLHost(u *url.URL) error {
	local := LocalHost(u.Hostname())
	if local && !s.o.AllowPrivate && !s.o.Dev {
		return errors.New("l'operatore non ha consentito gli indirizzi interni (REGIA_CONNECTOR_ALLOW_PRIVATE)")
	}
	if !local && u.Scheme != "https" && !s.o.Dev {
		return errors.New("verso un servizio esterno serve https://")
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && (ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast()) {
		return errors.New("indirizzo non consentito")
	}
	if net.ParseIP(u.Hostname()) == nil && len(u.Hostname()) > 253 {
		return errors.New("nome dell'host troppo lungo")
	}
	return nil
}

// CreateProvider aggiunge un fornitore; la chiave si cifra con la chiave applicativa legata all'id.
func (s *Service) CreateProvider(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ProviderInput) (*ProviderRow, error) {
	if _, err := s.cleanProvider(&in, nil); err != nil {
		return nil, err
	}
	n, err := aisql.New(tx).CountProviders(ctx)
	if err != nil {
		return nil, err
	}
	if n >= 20 {
		return nil, invalid("name", "ai.too_many_providers", "al massimo 20 fornitori")
	}
	id := db.NewID()
	var sealed []byte
	if in.secret != "" {
		var err error
		if sealed, err = s.o.Box.Seal([]byte(in.secret), secretContext(id)); err != nil {
			return nil, err
		}
	}
	if err := aisql.New(tx).CreateProvider(ctx, aisql.CreateProviderParams{ID: id, Kind: in.Kind, Name: in.Name,
		BaseUrl: sqlval.OptionalString(in.BaseURL), SecretEnc: sealed, NoToolsModels: in.NoToolsModels, PriceInputUsd: in.PriceInput,
		PriceOutputUsd: in.PriceOutput, Region: sqlval.OptionalString(in.Region), ProjectID: sqlval.OptionalString(in.ProjectID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "ai.provider.create", EntityType: "ai_provider", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		providerCreateAudit{Kind: in.Kind, BaseURL: in.BaseURL, Key: in.secret != "", Region: in.Region, ProjectID: in.ProjectID}); err != nil {
		return nil, err
	}
	return s.provider(ctx, tx, id)
}

// UpdateProvider modifica un fornitore (il tipo non cambia).
func (s *Service) UpdateProvider(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ProviderInput) (*ProviderRow, error) {
	prev, err := s.provider(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.cleanProvider(&in, prev); err != nil {
		return nil, err
	}
	sealed := prev.secret
	keyChanged := false
	switch {
	case in.secret != "":
		if sealed, err = s.o.Box.Seal([]byte(in.secret), secretContext(id)); err != nil {
			return nil, err
		}
		keyChanged = true
	case in.RemoveKey:
		sealed, keyChanged = nil, true
	}
	if err := aisql.New(tx).UpdateProvider(ctx, aisql.UpdateProviderParams{ID: id, Name: in.Name, BaseUrl: sqlval.OptionalString(in.BaseURL),
		SecretEnc: sealed, NoToolsModels: in.NoToolsModels, PriceInputUsd: in.PriceInput, PriceOutputUsd: in.PriceOutput,
		Region: sqlval.OptionalString(in.Region), ProjectID: sqlval.OptionalString(in.ProjectID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "ai.provider.update", EntityType: "ai_provider", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		providerUpdateAudit{BaseURL: in.BaseURL, KeyChanged: keyChanged, Region: in.Region, ProjectID: in.ProjectID}); err != nil {
		return nil, err
	}
	return s.provider(ctx, tx, id)
}

// DeleteProvider toglie un fornitore che nessun livello e nessuna funzione usa.
func (s *Service) DeleteProvider(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if _, err := s.provider(ctx, tx, id); err != nil {
		return err
	}
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return err
	}
	used := st.Fast.ProviderID == id || st.Deep.ProviderID == id
	for _, r := range st.Routes {
		used = used || r.ProviderID == id
	}
	if used {
		return &Error{Status: 409, Code: "ai.provider_in_use", Msg: "il fornitore è usato da un livello o da una funzione: cambiali prima di toglierlo"}
	}
	if err := aisql.New(tx).DeleteProvider(ctx, id); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "ai.provider.delete", EntityType: "ai_provider", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// instance crea l'adattatore del fornitore con la chiave decifrata (solo in memoria).
func (s *Service) instance(p *ProviderRow) (Provider, Kind, error) {
	k, ok := s.kinds[p.Kind]
	if !ok {
		return nil, Kind{}, &Error{Status: 409, Code: "ai.kind_unavailable", Msg: "il tipo di fornitore non è disponibile in questa installazione"}
	}
	cfg := ProviderConfig{BaseURL: p.BaseURL, Local: p.Local, Region: p.Region, ProjectID: p.ProjectID}
	if len(p.secret) > 0 {
		key, err := s.o.Box.Open(p.secret, secretContext(p.ID))
		if err != nil {
			return nil, k, &Error{Status: 409, Code: "ai.key_unreadable", Msg: "la chiave del fornitore non si decifra: inseriscila di nuovo"}
		}
		cfg.APIKey = string(key)
	}
	hc, err := s.httpClient(p)
	if err != nil {
		return nil, k, err
	}
	cfg.HTTPClient = hc
	prov, err := k.New(cfg)
	return prov, k, err
}

// Anche la costruzione del client può consultare un gestore di credenziali.
// La lettura della configurazione termina prima di qualsiasi accesso alla rete.
func (s *Service) probeSettings(ctx context.Context, tenantID, id string, chooseModel bool) (*ProviderRow, string, error) {
	var p *ProviderRow
	var model string
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		p, err = s.provider(ctx, tx, id)
		if err == nil && chooseModel {
			model = s.testModel(ctx, tx, p, s.kinds[p.Kind])
		}
		return err
	})
	return p, model, err
}

// ProviderModels elenca i modelli del fornitore configurato con quell'id, nell'organizzazione. Interroga il servizio con le impostazioni salvate, senza cambiarle.
func (s *Service) ProviderModels(ctx context.Context, tenantID, id string) ([]ModelInfo, error) {
	p, _, err := s.probeSettings(ctx, tenantID, id, false)
	if err != nil {
		return nil, err
	}
	prov, k, err := s.instance(p)
	if err != nil {
		return nil, err
	}
	return providerModels(ctx, prov, k)
}

// Unisce i modelli dichiarati dal servizio a quelli proposti da Regia.
func providerModels(ctx context.Context, prov Provider, k Kind) ([]ModelInfo, error) {
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	list, err := prov.Models(cctx)
	if err != nil {
		return nil, err
	}
	for _, m := range k.Proposed {
		i := slices.IndexFunc(list, func(x ModelInfo) bool { return x.ID == m.ID })
		if i < 0 {
			list = append(list, m)
		} else if list[i].Tier == "" {
			list[i].Tier = m.Tier
		}
	}
	return list, nil
}

// TestResult è l'esito della prova di connessione di un fornitore.
type TestResult struct {
	OK bool `json:"ok"`
	// Models sono i modelli del fornitore (quelli dichiarati dal servizio uniti ai proposti).
	Models []ModelInfo `json:"models"`
	// Model è il modello provato (Bedrock, Vertex), se la prova ne usa uno.
	Model string `json:"model,omitempty"`
	// NoTools sono i modelli che il servizio dichiara senza strumenti, segnati adesso come tali.
	NoTools   []string `json:"no_tools"`
	LatencyMS int64    `json:"latency_ms"`
}

// TestProvider prova la connessione: elenca i modelli e, per i cloud senza elenco, verifica
// credenziali, regione e accesso a un modello con il conteggio dei token (gratuito, niente
// testo generato). I modelli che il servizio dichiara senza strumenti (Ollama) si aggiungono
// a quelli segnati: fanno solo riassunti e bozze, e l'interfaccia lo dice. Non consuma budget.
func (s *Service) TestProvider(ctx context.Context, tenantID string, actor engine.Actor, id, model string) (*TestResult, error) {
	model = strings.TrimSpace(model)
	if utf8.RuneCountInString(model) > 200 {
		return nil, invalid("model", "ai.model_required", "modello non valido")
	}
	p, fallback, err := s.probeSettings(ctx, tenantID, id, model == "")
	if err != nil {
		return nil, err
	}
	start := s.o.Now()
	prov, k, err := s.instance(p)
	if err != nil {
		return nil, err
	}
	list, err := providerModels(ctx, prov, k)
	if err != nil {
		return nil, err
	}
	out := &TestResult{OK: true, Models: list, NoTools: []string{}}
	if t, ok := prov.(Tester); ok {
		if model == "" {
			model = fallback
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if err := t.Test(cctx, model); err != nil {
			return nil, err
		}
		out.Model = model
	}
	out.LatencyMS = s.o.Now().Sub(start).Milliseconds()
	marked := p.NoToolsModels
	for _, m := range list {
		if m.Tools != nil && !*m.Tools && !slices.Contains(marked, m.ID) && len(marked) < 100 {
			marked = append(marked, m.ID)
			out.NoTools = append(out.NoTools, m.ID)
		}
	}
	err = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		// Durante la chiamata un altro amministratore può aver cambiato il
		// fornitore. Il risultato appartiene solo alla configurazione letta.
		q := aisql.New(tx)
		updated, err := q.LockProviderVersion(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !p.configuredAt.Equal(updated) {
			return &Error{Status: 409, Code: "ai.provider_changed", Msg: i18n.Tc(ctx, "ai.provider_changed")}
		}
		if len(out.NoTools) > 0 {
			if err := q.MarkNoToolsModels(ctx, aisql.MarkNoToolsModelsParams{ID: id, NoToolsModels: marked}); err != nil {
				return err
			}
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "ai.provider.test", EntityType: "ai_provider", EntityID: id,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			providerTestAudit{Models: len(list), Model: out.Model, NoTools: out.NoTools})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// testModel sceglie il modello da provare: quello di un livello che usa il fornitore,
// altrimenti il primo proposto da Regia.
func (s *Service) testModel(ctx context.Context, tx pgx.Tx, p *ProviderRow, k Kind) string {
	if st, err := LoadSettings(ctx, tx); err == nil {
		for _, c := range []TierChoice{st.Fast, st.Deep} {
			if c.ProviderID == p.ID && c.Model != "" {
				return c.Model
			}
		}
	}
	for _, m := range k.Proposed {
		if m.Tier == TierFast {
			return m.ID
		}
	}
	if len(k.Proposed) > 0 {
		return k.Proposed[0].ID
	}
	return ""
}

// Kinds sono i tipi di fornitore disponibili, nell'ordine di registrazione.
func (s *Service) Kinds() []Kind {
	out := make([]Kind, 0, len(s.order))
	for _, k := range s.order {
		out = append(out, s.kinds[k])
	}
	return out
}

// toolsFor: il modello del fornitore sa chiamare strumenti?
func toolsFor(p *ProviderRow, model string) bool {
	return !slices.Contains(p.NoToolsModels, model)
}
