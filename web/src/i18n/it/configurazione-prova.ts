// Ambiente di prova e promuovi (area «configurazione»): tenant di prova collegato, confronto e promozione.
// Le chiavi iniziano con «configurazione.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "configurazione.prova.path": "configurazione / ambiente di prova",
  "configurazione.prova.title": "Ambiente di prova",
  "configurazione.prova.nav": "Ambiente di prova",
  "configurazione.prova.intro":
    "Prima di cambiare processi, tipi, campi e gate di rilascio in uso, provali in un ambiente di prova: una copia separata della configurazione. Quando va bene, promuovi nel principale solo ciò che scegli.",

  "configurazione.prova.scope.title": "Cosa si copia e cosa si promuove",
  "configurazione.prova.scope.copia": "Si copia:",
  "configurazione.prova.scope.copiaTesto":
    "tipi, campi e opzioni, spazi, processi pubblicati, gate di rilascio, organi di governo, tipi di valutazione, cataloghi di requisiti e le impostazioni dei moduli. Se lo chiedi, anche un piccolo campione di elementi con titoli generici e senza testi, valori né persone.",
  "configurazione.prova.scope.promuovi": "Si promuove:",
  "configurazione.prova.scope.promuoviTesto":
    "campi (con le opzioni), tipi (con i loro campi), processi (come versione nuova pubblicata: le richieste già avviate restano sulla loro, le sposti dalla pagina Processi), gate di rilascio, organi di governo e cataloghi di requisiti. Ogni promozione finisce nel registro di audit di entrambi gli ambienti.",
  "configurazione.prova.scope.no": "Non si copia né si promuove:",
  "configurazione.prova.scope.noTesto":
    "persone, ruoli e permessi, dati e documenti veri, importi e budget, regole di applicabilità e di efficacia dei controlli, integrazioni e token.",

  "configurazione.prova.none.title": "Non hai ancora un ambiente di prova",
  "configurazione.prova.none.text":
    "Creandolo si prepara un'organizzazione di prova collegata a questa, di cui sei l'amministratore. La trovi nel menu delle organizzazioni; una barra in cima ricorda sempre dove ti trovi.",
  "configurazione.prova.none.sample": "Includi un campione anonimizzato di elementi",
  "configurazione.prova.none.sampleHelp":
    "Pochi elementi per tipo, con titolo generico e senza testi, valori dei campi né persone.",
  "configurazione.prova.none.create": "Crea l'ambiente di prova",
  "configurazione.prova.none.creating": "Creo l'ambiente di prova…",

  "configurazione.prova.linked.title": "Ambiente di prova collegato",
  "configurazione.prova.linked.inProva": "Sei nell'ambiente di prova",
  "configurazione.prova.linked.prova": "La prova è «{name}».",
  "configurazione.prova.linked.principale": "Il principale è «{name}». Qui puoi cambiare tutto senza toccarlo.",
  "configurazione.prova.linked.date": "Creata il {created} · riallineata il {refreshed}",
  "configurazione.prova.linked.campione": "con campione di elementi",
  "configurazione.prova.linked.entra": "Entra nell'ambiente di prova",
  "configurazione.prova.linked.tornaPrincipale": "Torna al principale",
  "configurazione.prova.linked.ricrea": "Ricrea la prova",
  "configurazione.prova.linked.ricreaSpiega":
    "La prova ricomincia da una copia nuova del principale: le modifiche non promosse e gli elementi creati nella prova si perdono.",
  "configurazione.prova.linked.ricreaConferma": "Sì, ricrea la prova",
  "configurazione.prova.linked.ricreo": "Ricreo la prova…",

  "configurazione.prova.promuovi.title": "Promuovi nel principale",
  "configurazione.prova.promuovi.dallaProva":
    "Ecco cosa hai cambiato qui rispetto alla copia di partenza. Scegli cosa portare nel principale.",
  "configurazione.prova.promuovi.dalPrincipale":
    "Ecco cosa la prova ha cambiato rispetto alla copia di partenza. Per promuovere, scegli cosa portare nel principale.",
  "configurazione.prova.promuovi.nessuna": "Nessuna differenza: la prova è uguale al principale.",
  "configurazione.prova.promuovi.fatto": {
    one: "Promosso {count} oggetto nel principale.",
    other: "Promossi {count} oggetti nel principale.",
  },
  "configurazione.prova.promuovi.bottone": { one: "Promuovi {count} oggetto", other: "Promuovi {count} oggetti" },
  "configurazione.prova.promuovi.promuovo": "Promuovo…",
  "configurazione.prova.promuovi.nota":
    "Tutto o niente: se un oggetto non è valido nel principale, non cambia nulla. I processi diventano una versione nuova pubblicata.",
  "configurazione.prova.promuovi.scegli": "Promuovi «{name}»",

  "configurazione.prova.kind.field": "Campi",
  "configurazione.prova.kind.type": "Tipi",
  "configurazione.prova.kind.process": "Processi",
  "configurazione.prova.kind.gate": "Gate di rilascio",
  "configurazione.prova.kind.body": "Organi di governo",
  "configurazione.prova.kind.catalog": "Cataloghi di requisiti",
  "configurazione.prova.change.added": "aggiunto",
  "configurazione.prova.change.modified": "modificato",
  "configurazione.prova.change.removed": "tolto",
  "configurazione.prova.cosaCambia": "Cosa cambia",
  "configurazione.prova.conflitto":
    "Anche il principale è cambiato dopo la copia: promuovendo si sostituisce la sua versione. Non è preselezionato.",
  "configurazione.prova.nessunDettaglio": "Nessun altro dettaglio.",
  "configurazione.prova.nelPrincipale": "Nel principale",
  "configurazione.prova.nellaProva": "Nella prova",

  "configurazione.prova.sub.field": "Campo «{name}»",
  "configurazione.prova.sub.option": "Opzione «{name}»",
  "configurazione.prova.sub.added": "aggiunto",
  "configurazione.prova.sub.removed": "tolto",

  "configurazione.prova.attr.name": "Nome",
  "configurazione.prova.attr.description": "Descrizione",
  "configurazione.prova.attr.data_type": "Tipo di dato",
  "configurazione.prova.attr.multi": "Più valori",
  "configurazione.prova.attr.settings": "Impostazioni",
  "configurazione.prova.attr.aliases": "Sinonimi",
  "configurazione.prova.attr.help": "Aiuto",
  "configurazione.prova.attr.default": "Valore predefinito",
  "configurazione.prova.attr.archived": "Archiviato",
  "configurazione.prova.attr.options": "Opzioni",
  "configurazione.prova.attr.plural_name": "Nome al plurale",
  "configurazione.prova.attr.icon": "Icona",
  "configurazione.prova.attr.color": "Colore",
  "configurazione.prova.attr.portal": "Apribile dal portale",
  "configurazione.prova.attr.labels": "Nomi nelle lingue",
  "configurazione.prova.attr.fields": "Campi del tipo",
  "configurazione.prova.attr.type": "Tipo",
  "configurazione.prova.attr.priority": "Priorità",
  "configurazione.prova.attr.applies_when": "Si applica quando",
  "configurazione.prova.attr.mode": "Modalità",
  "configurazione.prova.attr.rules": "Regole",
  "configurazione.prova.attr.override_enabled": "Override ammesso",
  "configurazione.prova.attr.override_hours": "Ore di override",
  "configurazione.prova.attr.kind": "Genere",
  "configurazione.prova.attr.approval_limit_cents": "Competenza massima",
  "configurazione.prova.attr.quorum": "Quorum",
  "configurazione.prova.attr.inline_decision": "Decisione in linea",
  "configurazione.prova.attr.definition": "Definizione",
  "configurazione.prova.attr.required": "Obbligatorio",
  "configurazione.prova.attr.ordinal": "Posizione",
  "configurazione.prova.attr.private": "Riservato",
  "configurazione.prova.attr.show_in_list": "Mostrato nell'elenco",
  "configurazione.prova.attr.condition": "Condizione",
  "configurazione.prova.attr.section": "Sezione",
  "configurazione.prova.attr.visible_when": "Visibile quando",
  "configurazione.prova.attr.required_from": "Obbligatorio da",
  "configurazione.prova.attr.category": "Categoria",

  "configurazione.prova.storico.title": "Promozioni fatte",
  "configurazione.prova.storico.vuoto": "Nessuna promozione ancora.",
  "configurazione.prova.storico.riga": {
    one: "{date} · {who} · {count} oggetto",
    other: "{date} · {who} · {count} oggetti",
  },
} satisfies Source;
