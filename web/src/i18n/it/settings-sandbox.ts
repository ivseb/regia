// Ambiente di prova e promuovi (area «configurazione»): tenant di prova collegato, confronto e promozione.
// Le chiavi iniziano con «settings.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "settings.prova.path": "configurazione / ambiente di prova",
  "settings.prova.title": "Ambiente di prova",
  "settings.prova.nav": "Ambiente di prova",
  "settings.prova.intro":
    "Prima di cambiare processi, tipi, campi e gate di rilascio in uso, provali in un ambiente di prova: una copia separata della configurazione. Quando va bene, promuovi nel principale solo ciò che scegli.",

  "settings.prova.scope.title": "Cosa si copia e cosa si promuove",
  "settings.prova.scope.copy": "Si copia:",
  "settings.prova.scope.copyText":
    "tipi, campi e opzioni, spazi, processi pubblicati, gate di rilascio, organi di governo, tipi di valutazione, cataloghi di requisiti e le impostazioni dei moduli. Se lo chiedi, anche un piccolo campione di elementi con titoli generici e senza testi, valori né persone.",
  "settings.prova.scope.promote": "Si promuove:",
  "settings.prova.scope.promoteText":
    "campi (con le opzioni), tipi (con i loro campi), processi (come versione nuova pubblicata: le richieste già avviate restano sulla loro, le sposti dalla pagina Processi), gate di rilascio, organi di governo e cataloghi di requisiti. Ogni promozione finisce nel registro di audit di entrambi gli ambienti.",
  "settings.prova.scope.no": "Non si copia né si promuove:",
  "settings.prova.scope.noText":
    "persone, ruoli e permessi, dati e documenti veri, importi e budget, regole di applicabilità e di efficacia dei controlli, integrazioni e token.",

  "settings.prova.none.title": "Non hai ancora un ambiente di prova",
  "settings.prova.none.text":
    "Creandolo si prepara un'organizzazione di prova collegata a questa, di cui sei l'amministratore. La trovi nel menu delle organizzazioni; una barra in cima ricorda sempre dove ti trovi.",
  "settings.prova.none.sample": "Includi un campione anonimizzato di elementi",
  "settings.prova.none.sampleHelp":
    "Pochi elementi per tipo, con titolo generico e senza testi, valori dei campi né persone.",
  "settings.prova.none.create": "Crea l'ambiente di prova",
  "settings.prova.none.creating": "Creo l'ambiente di prova…",

  "settings.prova.linked.title": "Ambiente di prova collegato",
  "settings.prova.linked.inTest": "Sei nell'ambiente di prova",
  "settings.prova.linked.prova": "La prova è «{name}».",
  "settings.prova.linked.principale": "Il principale è «{name}». Qui puoi cambiare tutto senza toccarlo.",
  "settings.prova.linked.date": "Creata il {created} · riallineata il {refreshed}",
  "settings.prova.linked.campione": "con campione di elementi",
  "settings.prova.linked.entra": "Entra nell'ambiente di prova",
  "settings.prova.linked.backToPrimary": "Torna al principale",
  "settings.prova.linked.recreate": "Ricrea la prova",
  "settings.prova.linked.recreateExplain":
    "La prova ricomincia da una copia nuova del principale: le modifiche non promosse e gli elementi creati nella prova si perdono.",
  "settings.prova.linked.recreateConfirm": "Sì, ricrea la prova",
  "settings.prova.linked.recreating": "Ricreo la prova…",

  "settings.prova.promote.title": "Promuovi nel principale",
  "settings.prova.promote.fromTest":
    "Ecco cosa hai cambiato qui rispetto alla copia di partenza. Scegli cosa portare nel principale.",
  "settings.prova.promote.fromMain":
    "Ecco cosa la prova ha cambiato rispetto alla copia di partenza. Per promuovere, scegli cosa portare nel principale.",
  "settings.prova.promote.nessuna": "Nessuna differenza: la prova è uguale al principale.",
  "settings.prova.promote.fatto": {
    one: "Promosso {count} oggetto nel principale.",
    other: "Promossi {count} oggetti nel principale.",
  },
  "settings.prova.promote.button": { one: "Promuovi {count} oggetto", other: "Promuovi {count} oggetti" },
  "settings.prova.promote.promoting": "Promuovo…",
  "settings.prova.promote.nota":
    "Tutto o niente: se un oggetto non è valido nel principale, non cambia nulla. I processi diventano una versione nuova pubblicata.",
  "settings.prova.promote.choose": "Promuovi «{name}»",

  "settings.prova.kind.field": "Campi",
  "settings.prova.kind.type": "Tipi",
  "settings.prova.kind.process": "Processi",
  "settings.prova.kind.gate": "Gate di rilascio",
  "settings.prova.kind.body": "Organi di governo",
  "settings.prova.kind.catalog": "Cataloghi di requisiti",
  "settings.prova.change.added": "aggiunto",
  "settings.prova.change.modified": "modificato",
  "settings.prova.change.removed": "tolto",
  "settings.prova.whatChanges": "Cosa cambia",
  "settings.prova.conflitto":
    "Anche il principale è cambiato dopo la copia: promuovendo si sostituisce la sua versione. Non è preselezionato.",
  "settings.prova.noDetail": "Nessun altro dettaglio.",
  "settings.prova.inMain": "Nel principale",
  "settings.prova.inSandbox": "Nella prova",

  "settings.prova.sub.field": "Campo «{name}»",
  "settings.prova.sub.option": "Opzione «{name}»",
  "settings.prova.sub.added": "aggiunto",
  "settings.prova.sub.removed": "tolto",

  "settings.prova.attr.name": "Nome",
  "settings.prova.attr.description": "Descrizione",
  "settings.prova.attr.data_type": "Tipo di dato",
  "settings.prova.attr.multi": "Più valori",
  "settings.prova.attr.settings": "Impostazioni",
  "settings.prova.attr.aliases": "Sinonimi",
  "settings.prova.attr.help": "Aiuto",
  "settings.prova.attr.default": "Valore predefinito",
  "settings.prova.attr.archived": "Archiviato",
  "settings.prova.attr.options": "Opzioni",
  "settings.prova.attr.plural_name": "Nome al plurale",
  "settings.prova.attr.icon": "Icona",
  "settings.prova.attr.color": "Colore",
  "settings.prova.attr.portal": "Apribile dal portale",
  "settings.prova.attr.labels": "Nomi nelle lingue",
  "settings.prova.attr.fields": "Campi del tipo",
  "settings.prova.attr.type": "Tipo",
  "settings.prova.attr.priority": "Priorità",
  "settings.prova.attr.applies_when": "Si applica quando",
  "settings.prova.attr.mode": "Modalità",
  "settings.prova.attr.rules": "Regole",
  "settings.prova.attr.override_enabled": "Override ammesso",
  "settings.prova.attr.override_hours": "Ore di override",
  "settings.prova.attr.kind": "Genere",
  "settings.prova.attr.approval_limit_cents": "Competenza massima",
  "settings.prova.attr.quorum": "Quorum",
  "settings.prova.attr.inline_decision": "Decisione in linea",
  "settings.prova.attr.definition": "Definizione",
  "settings.prova.attr.required": "Obbligatorio",
  "settings.prova.attr.ordinal": "Posizione",
  "settings.prova.attr.private": "Riservato",
  "settings.prova.attr.show_in_list": "Mostrato nell'elenco",
  "settings.prova.attr.condition": "Condizione",
  "settings.prova.attr.section": "Sezione",
  "settings.prova.attr.visible_when": "Visibile quando",
  "settings.prova.attr.required_from": "Obbligatorio da",
  "settings.prova.attr.category": "Categoria",

  "settings.prova.storico.title": "Promozioni fatte",
  "settings.prova.storico.vuoto": "Nessuna promozione ancora.",
  "settings.prova.storico.riga": {
    one: "{date} · {who} · {count} oggetto",
    other: "{date} · {who} · {count} oggetti",
  },
} satisfies Source;
