package tools

// Strumenti delle proposte per il client MCP (ondata E): leggere le proposte aperte di un elemento
// e registrare casi di test, story e impatti scritti dal modello del client. Qui ci sono solo nome,
// descrizione e schema (per il controllo degli schemi in schema_test.go); li esegue il server MCP
// (internal/ai/mcpserver) con il livello AI, che applica i controlli delle funzioni A, C e D.

// Spec descrive uno strumento senza esecuzione.
type Spec struct {
	Name        string
	Description string
	Schema      map[string]any
	// Write: registra qualcosa (una proposta); non c'è per i token di sola lettura.
	Write bool
}

// Nomi degli strumenti delle proposte.
const (
	ToolReadProposals    = "leggi_proposte"
	ToolProposeTestCases = "proponi_casi_di_test"
	ToolProposeStories   = "proponi_story"
	ToolProposeImpacts   = "proponi_impatti"
)

func arr(desc string, items map[string]any) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": items, "minItems": 1, "maxItems": 30}
}

func enum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

var confidence = enum("«alta» se la voce viene da qualcosa di scritto nell'elemento, «media» se la ricavi, «bassa» se è un'ipotesi", "alta", "media", "bassa")

var replace = map[string]any{"type": "boolean", "description": "true = supera prima le proposte ancora aperte scritte da te (dall'assistente) per questo elemento; di default le nuove si aggiungono"}

const proposeNote = " Non crea niente: le proposte finiscono nella scheda dell'elemento in Regia, dove la persona le rilegge, le cambia, le crea o le scarta. Regia scarta le voci che non passano i suoi controlli e dice perché. Prima leggi l'elemento («leggi») e le proposte aperte («leggi_proposte»): proponi solo ciò che manca e che viene da qualcosa di scritto."

// ProposalSpecs sono gli strumenti delle proposte, prima la lettura.
func ProposalSpecs() []Spec { return proposalSpecs }

var proposalSpecs = []Spec{
	{Name: ToolReadProposals,
		Description: "Legge le proposte ancora da decidere della persona su un elemento: i casi di test proposti per una story, le story proposte per un epic, le applicazioni impattate proposte per una richiesta. Per ognuna l'origine (Regia o assistente), la confidenza, il motivo e il contenuto.",
		Schema:      obj(map[string]any{"elemento": str("chiave della story, dell'epic o della richiesta (es. WEB-12, DEM-3)")}, "elemento")},
	{Name: ToolProposeTestCases, Write: true,
		Description: "Propone casi di test manuali che verificano una story: al massimo 6 aperti per story, ognuno con titolo, precondizioni, da 1 a 20 passi (azione, risultato atteso, dati), motivo (quale criterio, requisito o bug verifica) e confidenza. Regia scarta i casi senza titolo o senza passi e i doppioni di casi esistenti o di proposte aperte." + proposeNote,
		Schema: obj(map[string]any{
			"story": str("chiave della story"),
			"casi": arr("i casi proposti", obj(map[string]any{
				"titolo":        str("titolo breve del caso"),
				"precondizioni": str("precondizioni, anche vuote"),
				"passi": arr("i passi, nell'ordine", obj(map[string]any{
					"azione": str("che cosa fa chi collauda"),
					"atteso": str("risultato atteso"),
					"dati":   str("dati da usare, anche vuoti"),
				}, "azione")),
				"motivo":     str("quale criterio, requisito o bug verifica"),
				"confidenza": confidence,
			}, "titolo", "passi")),
			"sostituisci": replace,
		}, "story", "casi")},
	{Name: ToolProposeStories, Write: true,
		Description: "Propone le story di un epic: al massimo 10 aperte per epic, ognuna con titolo («Come … voglio … per …» o breve), descrizione di una o due frasi, da 1 a 12 criteri di accettazione verificabili, stima indicativa in punti (1, 2, 3, 5, 8 o 13; si tiene solo se la story ha il campo), motivo e confidenza. Regia scarta le story senza titolo o senza criteri e quelle simili a una story esistente o a una proposta aperta, anche scritte con altre parole." + proposeNote,
		Schema: obj(map[string]any{
			"epic": str("chiave dell'epic"),
			"story": arr("le story proposte", obj(map[string]any{
				"titolo":      str("titolo della story"),
				"descrizione": str("una o due frasi"),
				"criteri":     map[string]any{"type": "array", "description": "criteri di accettazione, uno per voce, senza il trattino", "items": map[string]any{"type": "string"}},
				"punti":       map[string]any{"type": "number", "description": "stima indicativa in punti"},
				"motivo":      str("quale parte dell'epic o della sua origine copre"),
				"confidenza":  confidence,
			}, "titolo", "criteri")),
			"sostituisci": replace,
		}, "epic", "story")},
	{Name: ToolProposeImpacts, Write: true,
		Description: "Propone le applicazioni del catalogo impattate da una richiesta: al massimo 8 aperte per richiesta, ognuna con la chiave o il codice dell'applicazione, il motivo, le fonti, il tipo di intervento e la confidenza. Regia scarta le applicazioni inesistenti, dismesse o non visibili, quelle già impattate o già proposte e quelle che hanno come fonte solo le dipendenze; aggiunge le fonti che trova (asset citati, richieste simili) e porta a «media» una confidenza «alta» che non ha un asset citato o una richiesta simile a sostegno." + proposeNote,
		Schema: obj(map[string]any{
			"richiesta": str("chiave della richiesta"),
			"impatti": arr("le applicazioni impattate proposte", obj(map[string]any{
				"applicazione": str("chiave (APP-3) o codice dell'applicazione, come in Regia"),
				"motivo":       str("perché la richiesta la tocca, in una o due frasi"),
				"fonti":        map[string]any{"type": "array", "description": "da dove viene la proposta", "items": enum("fonte", "testo", "asset", "catalogo", "simili", "dipendenze")},
				"intervento":   enum("tipo di intervento", "new", "change", "config", "decommission", "none"),
				"confidenza":   confidence,
			}, "applicazione")),
			"sostituisci": replace,
		}, "richiesta", "impatti")},
}
