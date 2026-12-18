// AI, ondata 6 (replica/ai.md §3): adattatori nativi e prova di connessione.
// Le chiavi iniziano con «ai.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "ai.kind.anthropic_bedrock": "Anthropic via AWS Bedrock",
  "ai.kind.anthropic_bedrock.help":
    "Claude dal tuo account AWS, nella regione che scegli (per esempio una regione europea). Servono la regione e una chiave API di Bedrock o le chiavi d'accesso di un utente IAM.",
  "ai.kind.anthropic_vertex": "Anthropic via Google Vertex AI",
  "ai.kind.anthropic_vertex.help":
    "Claude dal tuo progetto Google Cloud, nella regione che scegli (per esempio europe-west8 o la multiregione eu). Servono la regione, il progetto e la chiave JSON di un service account.",
  "ai.kind.openai": "OpenAI",
  "ai.kind.openai.help":
    "I modelli GPT con l'API di OpenAI: strumenti, ragionamento e cache del prompt. Serve una chiave dell'API.",
  "ai.kind.openai.url":
    "Lascia vuoto per l'indirizzo standard. Cambialo solo se OpenAI ti ha dato un indirizzo diverso, per esempio quello per la residenza dei dati in Europa.",
  "ai.kind.gemini": "Google Gemini",
  "ai.kind.gemini.help":
    "I modelli Gemini con l'API di Google: strumenti, ragionamento e cache del prompt. Serve una chiave dell'API, che si crea in Google AI Studio.",
  "ai.kind.ollama": "Ollama",
  "ai.kind.ollama.help":
    "Modelli installati sul tuo server Ollama: i dati restano nella tua rete. La prova di connessione elenca i modelli e segnala quelli che non sanno usare gli strumenti.",
  "ai.kind.ollama.url":
    "L'indirizzo del server Ollama, senza /v1 (per esempio http://ollama.lan:11434). La chiave serve solo se Ollama sta dietro un proxy che la chiede.",

  "ai.cfg6.test": "Prova la connessione",
  "ai.cfg6.testOk": "Connessione riuscita in {ms} ms.",
  "ai.cfg6.testModel": "Modello provato: {model} (conteggio dei token, nessun costo).",
  "ai.cfg6.testNoTools":
    "Segnati come senza strumenti, perché il servizio lo dice: {models}. Con questi modelli l'assistente fa solo riassunti e bozze.",
  "ai.cfg6.noToolsTag": "senza strumenti",
  "ai.cfg6.modelNoTools":
    "Questo modello non sa usare gli strumenti: l'assistente non legge i dati di Regia e fa solo riassunti e bozze.",
  "ai.cfg6.baseUrlOptional": "Indirizzo del servizio (facoltativo)",
  "ai.cfg6.region": "Regione",
  "ai.cfg6.regionAws":
    "La regione AWS dove gira il modello. Per tenere i dati in Europa scegline una europea, per esempio eu-central-1 (Francoforte) o eu-south-1 (Milano), dove il modello è disponibile.",
  "ai.cfg6.regionGcp":
    "La regione di Vertex AI. Per tenere i dati in Europa usa una regione europea (per esempio europe-west8, Milano) o la multiregione eu.",
  "ai.cfg6.project": "ID del progetto Google Cloud",
  "ai.cfg6.projectHelp": "Se lo lasci vuoto si prende dalla chiave del service account.",
  "ai.cfg6.awsCreds": "Credenziali AWS",
  "ai.cfg6.awsModeKey": "Chiave API di Bedrock",
  "ai.cfg6.awsModeIam": "Chiavi d'accesso IAM",
  "ai.cfg6.awsApiKey": "Chiave API di Bedrock",
  "ai.cfg6.awsApiKeyHelp": "Si crea nella console di Amazon Bedrock.",
  "ai.cfg6.awsKeyId": "ID della chiave d'accesso",
  "ai.cfg6.awsSecret": "Chiave d'accesso segreta",
  "ai.cfg6.awsToken": "Token di sessione (facoltativo)",
  "ai.cfg6.awsTokenHelp":
    "Solo per credenziali temporanee, che scadono: per un uso continuo meglio un utente IAM dedicato con il solo permesso di invocare i modelli.",
  "ai.cfg6.serviceAccount": "Chiave JSON del service account",
  "ai.cfg6.serviceAccountPlaceholder": '{"type": "service_account", …}',
  "ai.cfg6.serviceAccountHelp":
    "Incolla il file JSON della chiave di un service account con il ruolo Vertex AI User. Si cifra con la chiave dell'organizzazione e non torna più indietro.",
  "ai.cfg6.credsSaved": "Credenziali salvate: lascia vuoto per non cambiarle",
  "ai.cfg6.priceHelpCloud":
    "Su Bedrock e Vertex i prezzi sono quelli del cloud: se li lasci vuoti Regia stima con il listino di Anthropic.",

  "ai.reason.auth": "Le credenziali non sono valide o non sono autorizzate.",
  "ai.reason.forbidden":
    "Le credenziali non possono usare questo modello in questa regione: controlla l'accesso al modello nel cloud.",
  "ai.reason.model_not_found": "Il modello non esiste, non è installato o non è disponibile in questa regione.",
  "ai.reason.network": "Il servizio non risponde: controlla l'indirizzo e che la rete lo raggiunga.",
  "ai.reason.not_found": "L'indirizzo non è giusto: controlla il percorso.",
  "ai.reason.rate_limit": "Troppe richieste in poco tempo: riprova fra poco.",
  "ai.reason.billing":
    "Il fornitore ha risposto con HTTP 402. Verifica il credito e la fatturazione presso il fornitore. Il limite mensile di Regia è separato. Le chiamate sono sospese per cinque minuti dal rifiuto. Il test di connessione può riuscire anche se la generazione è sospesa.",
  "ai.reason.quota": "La quota o il credito del fornitore sono esauriti.",
  "ai.reason.tools_unsupported": "Il modello non sa usare gli strumenti.",
  "ai.reason.provider_down": "Il servizio del fornitore non è disponibile in questo momento.",
  "ai.reason.config": "La configurazione del fornitore non è completa.",
  "ai.reason.bad_response": "La risposta del servizio non si riconosce: è del tipo giusto?",
} satisfies Source;
