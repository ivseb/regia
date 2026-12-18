// Regole tra richiesta e progetto e confronto tra due dati: eventi «un elemento collegato entra in…», azioni sul
// collegato, «un altro dato» nelle condizioni. Le chiavi iniziano con «regole.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "regole.spiega": "Spiegazione",
  "regole.cond.confronta": "Confronta con",
  "regole.cond.unValore": "un valore",
  "regole.cond.unAltroDato": "un altro dato",
  "regole.cond.altroDato": "L'altro dato",
  "regole.cond.aiuto":
    "Per confrontare due dati dello stesso elemento, per esempio la stima massima con il budget approvato, scegli «un altro dato». Se uno dei due manca, la condizione non è vera.",
  "regole.cond.badRef": "«{value}» non è un dato: un altro dato si scrive tra graffe, per esempio {budget_approvato}",
  "regole.evento.gruppo": "Un elemento collegato",
  "regole.evento.scelta": "un elemento collegato entra in una fase…",
  "regole.evento.modo": "Come indicare la fase dell'elemento collegato",
  "regole.evento.nomeFase": "Nome della fase dell'elemento collegato",
  "regole.evento.nomeFaseEsempio": "Nome della fase",
  "regole.evento.aiuto":
    "L'elemento collegato di una richiesta è il suo progetto; quello di un progetto è la richiesta da cui nasce. Meglio indicare la fase per significato: vale anche se la fase è stata ribattezzata o ha un nome diverso nell'altro processo.",
  "regole.evento.collegato.phase": "un elemento collegato entra nella fase «{value}»",
  "regole.evento.collegato.meaning": "un elemento collegato entra in una fase con il significato «{value}»",
  "regole.evento.collegato.category": "un elemento collegato entra in una fase «{value}»",
  "regole.modo.significato": "per significato",
  "regole.modo.nome": "per nome",
  "regole.modo.categoria": "per categoria",
  "regole.tipo.create_project": "Crea il progetto dalla richiesta",
  "regole.tipo.set_linked_phase": "Cambia fase agli elementi collegati",
  "regole.tipo.register_in_portfolio": "Registra il progetto nel portafoglio",
  "regole.azione.create_project": "crea il progetto dalla richiesta",
  "regole.azione.create_projectTesto": "Dalla richiesta nasce il progetto.",
  "regole.azione.create_projectAiuto":
    "Come la creazione a mano, con i dati, i ruoli e gli impatti della richiesta. Se la richiesta ha già un progetto, o non è ancora approvata, non fa nulla.",
  "regole.azione.register_in_portfolio": "registra il progetto nel portafoglio",
  "regole.azione.register_in_portfolioTesto": "Il progetto entra nel portafoglio.",
  "regole.azione.register_in_portfolioAiuto":
    "Per un progetto nato senza richiesta: crea la richiesta d'origine con il suo titolo e la sua descrizione, con la stessa unità e lo stesso sponsor se ci sono, la collega e la lascia nella fase iniziale. Se il progetto ha già una richiesta, non fa nulla.",
  "regole.azione.set_linked_phase": "porta gli elementi collegati nella fase «{phase}»",
  "regole.azione.set_linked_phaseSignificato": "porta gli elementi collegati in una fase con il significato «{phase}»",
  "regole.azione.set_linked_phaseAiuto":
    "Porta il progetto di una richiesta, o la richiesta d'origine di un progetto, nella fase scelta. Chi non può fare quel passaggio viene saltato, e la cronologia lo scrive.",
  "regole.azione.faseCollegatiModo": "Come indicare la fase degli elementi collegati",
  "regole.azione.faseCollegatiNome": "Nome della fase degli elementi collegati",
} satisfies Source;
