// Regole tra richiesta e progetto e confronto tra due dati: eventi «un elemento collegato entra in…», azioni sul
// collegato, «un altro dato» nelle condizioni. Le chiavi iniziano con «rules.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "rules.spiega": "Spiegazione",
  "rules.cond.confronta": "Confronta con",
  "rules.cond.unValore": "un valore",
  "rules.cond.unAltroDato": "un altro dato",
  "rules.cond.altroDato": "L'altro dato",
  "rules.cond.aiuto":
    "Per confrontare due dati dello stesso elemento, per esempio la stima massima con il budget approvato, scegli «un altro dato». Se uno dei due manca, la condizione non è vera.",
  "rules.cond.badRef": "«{value}» non è un dato: un altro dato si scrive tra graffe, per esempio {budget_approvato}",
  "rules.evento.gruppo": "Un elemento collegato",
  "rules.evento.scelta": "un elemento collegato entra in una fase…",
  "rules.evento.modo": "Come indicare la fase dell'elemento collegato",
  "rules.evento.nomeFase": "Nome della fase dell'elemento collegato",
  "rules.evento.nomeFaseEsempio": "Nome della fase",
  "rules.evento.aiuto":
    "L'elemento collegato di una richiesta è il suo progetto; quello di un progetto è la richiesta da cui nasce. Meglio indicare la fase per significato: vale anche se la fase è stata ribattezzata o ha un nome diverso nell'altro processo.",
  "rules.evento.collegato.phase": "un elemento collegato entra nella fase «{value}»",
  "rules.evento.collegato.meaning": "un elemento collegato entra in una fase con il significato «{value}»",
  "rules.evento.collegato.category": "un elemento collegato entra in una fase «{value}»",
  "rules.modo.significato": "per significato",
  "rules.modo.nome": "per nome",
  "rules.modo.categoria": "per categoria",
  "rules.tipo.create_project": "Crea il progetto dalla richiesta",
  "rules.tipo.set_linked_phase": "Cambia fase agli elementi collegati",
  "rules.tipo.register_in_portfolio": "Registra il progetto nel portafoglio",
  "rules.azione.create_project": "crea il progetto dalla richiesta",
  "rules.azione.create_projectTesto": "Dalla richiesta nasce il progetto.",
  "rules.azione.create_projectAiuto":
    "Come la creazione a mano, con i dati, i ruoli e gli impatti della richiesta. Se la richiesta ha già un progetto, o non è ancora approvata, non fa nulla.",
  "rules.azione.register_in_portfolio": "registra il progetto nel portafoglio",
  "rules.azione.register_in_portfolioTesto": "Il progetto entra nel portafoglio.",
  "rules.azione.register_in_portfolioAiuto":
    "Per un progetto nato senza richiesta: crea la richiesta d'origine con il suo titolo e la sua descrizione, con la stessa unità e lo stesso sponsor se ci sono, la collega e la lascia nella fase iniziale. Se il progetto ha già una richiesta, non fa nulla.",
  "rules.azione.set_linked_phase": "porta gli elementi collegati nella fase «{phase}»",
  "rules.azione.set_linked_phaseSignificato": "porta gli elementi collegati in una fase con il significato «{phase}»",
  "rules.azione.set_linked_phaseAiuto":
    "Porta il progetto di una richiesta, o la richiesta d'origine di un progetto, nella fase scelta. Chi non può fare quel passaggio viene saltato, e la cronologia lo scrive.",
  "rules.azione.faseCollegatiModo": "Come indicare la fase degli elementi collegati",
  "rules.azione.faseCollegatiNome": "Nome della fase degli elementi collegati",
} satisfies Source;
