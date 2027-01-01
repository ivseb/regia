// Cabina di portafoglio: ControlRoom.tsx, CampaignSummary.tsx e, per il pacchetto della seduta, MeetingPack.tsx.
import type { Source } from "../types";

export default {
  "work.cabina.rank.all": "Mostra tutte ({count})",
  "work.cabina.rank.less": "Mostra solo fino alla linea e le prime sotto",
  "work.cabina.ranking": "Graduatoria e linea di taglio",
  "work.cabina.capacity": "Capacità dei team",
  "work.cabina.capacityHelp":
    "Carico delle richieste sopra la linea più il resto del piano, sulla capacità settimanale di ogni team. Tocca un team per vedere chi lo occupa.",
  "work.cabina.scenarios": "Scenari",
  "work.cabina.csv": "Esporta il CSV",
  "work.roadmap.noMonth": "Da pianificare",

  // Budget
  "work.cabina.budget": "Budget disponibile",
  "work.cabina.budgetLess": "Togli {amount} k€",
  "work.cabina.budgetMore": "Aggiungi {amount} k€",
  "work.cabina.plafond": "Budget {name}: {envelope} · approvato {allocated} · restano {residual}",
  "work.cabina.src.allocation": "Quanto resta a {unit}, {period}: {amount} su {total}.",
  "work.cabina.src.areaPending": "Di questi, {amount} sono già chiesti e aspettano una firma.",
  "work.cabina.src.areaOver": "{unit}, {period}: {amount} oltre il suo budget di {total}.",
  "work.cabina.src.areaNoBudget":
    "{unit} non ha ancora un budget per {period}: puoi scrivere qui un importo per provare.",
  "work.cabina.src.fiscalYear": "Budget dell'esercizio {name}, collegato alla Finanza.",
  "work.cabina.src.plafond":
    "Si parte da quanto resta del budget {name} ({amount}): il Portafoglio non è ancora collegato alla Finanza.",
  "work.cabina.src.manual": "Valore impostato a mano.",
  "work.cabina.src.simulation": "Simulazione: il budget salvato non cambia.",
  "work.cabina.src.none": "Nessun budget: scrivilo o collega un esercizio in Finanza.",
  "work.cabina.src.areaNone":
    "{unit} non ha un budget per {period}, oppure lo vedono solo chi guida l'area, Finanza e il PMO: puoi scrivere qui un importo per provare.",
  "work.cabina.src.areaNoPeriod": "Scegli un periodo per confrontare le richieste di {unit} con il suo budget.",
  "work.cabina.src.link": "Collega il Portafoglio al budget dell'anno",
  "work.cabina.src.useCeiling": "Usa quanto resta del budget ({amount})",

  // Budget delle aree
  "work.areas.title": "Budget delle aree, {period}",
  "work.areas.help": "Premi il nome di un'area per confrontare le sue richieste con quanto le resta.",
  "work.areas.over": "Oltre il budget: {names}",

  // Esito
  "work.cabina.stat.inside": "Dentro",
  "work.cabina.stat.insideOf": "{n} di {total}",
  "work.cabina.stat.committed": "Da coprire",
  "work.cabina.stat.residual": "Budget residuo",
  "work.cabina.stat.overloaded": "Team in sovraccarico",
  "work.cabina.stat.none": "nessuno",
  "work.cabina.stat.end": "Fine prevista",

  // Linea di taglio
  "work.cabina.cutControl": "Linea di taglio",
  "work.cabina.cutUp": "Sposta la linea di taglio su di una richiesta",
  "work.cabina.cutDown": "Sposta la linea di taglio giù di una richiesta",
  "work.cabina.cutAfter": "dopo la posizione {n}",
  "work.cabina.cutSlider": "Linea di taglio",
  "work.cabina.cutLabel": "Taglio",
  "work.cabina.cutHelp": "Trascina, oppure usa le frecce su e giù (Home e Fine per gli estremi)",

  // Righe
  "work.cabina.col.dates": "Date previste",
  "work.cabina.col.load": "Carico dei team",
  "work.cabina.row.sponsor": "sponsor {name}",
  "work.cabina.row.noSponsor": "Senza sponsor",
  "work.cabina.row.overload": "Sovraccarico: {team} al {pct}. Mostra chi lo occupa",
  "work.cabina.risk.late": "Oltre la scadenza",
  "work.cabina.risk.unplanned": "Non pianificata",
  "work.cabina.risk.no_estimate": "Senza stima",
  "work.cabina.risk.no_score": "Non valutata",
  "work.cabina.why.pinned": "forzata a mano: {reason}",
  "work.cabina.why.mandatory": "obbligo normativo",
  "work.cabina.why.mandatoryDeadline": "obbligo normativo · scadenza {date}",
  "work.cabina.why.noScore": "non ancora valutata: in coda",
  "work.cabina.why.first": "punteggio più alto: {score}",
  "work.cabina.why.afterMandatory": "sotto {prev}: non è un obbligo",
  "work.cabina.why.belowPinned": "sotto {prev}, posizionata a mano",
  "work.cabina.why.lowerScore": "punteggio {score} contro {prevScore} di {prev}",
  "work.cabina.why.tie": "pari punteggio con {prev}: decide la scadenza",

  // Capacità
  "work.cabina.overWeeks": {
    one: "{count} settimana oltre la capacità",
    other: "{count} settimane oltre la capacità",
  },
  "work.cabina.withinCapacity": "dentro la capacità",
  "work.cabina.who": "Chi occupa {team}",
  "work.cabina.whoNone": "Sopra la linea nessuna richiesta chiede questo team.",
  "work.cabina.days": "{days} gg",
  "work.cabina.daysOver": "{days} gg nelle settimane piene",
  "work.cabina.suggest.after": "Sposta {key} dopo {after}: libera la capacità di {team}.",
  "work.cabina.suggest.afterPartial": "Sposta {key} dopo {after}: alleggerisce {team}, ma da solo non basta.",
  "work.cabina.suggest.end": "Sposta {key} in fondo: libera la capacità di {team}.",
  "work.cabina.suggest.endPartial": "Sposta {key} in fondo: alleggerisce {team}, ma da solo non basta.",
  "work.cabina.suggest.apply": "Proponi lo spostamento",
  "work.cabina.suggest.cannot": "Non hai il permesso di spostarla.",
  "work.cabina.suggest.none": "Nessuna richiesta spostabile: restano solo gli obblighi normativi.",

  // Scenari
  "work.cabina.sc.name": "Nome dello scenario",
  "work.cabina.sc.save": "Salva lo scenario (taglio dopo {n})",
  "work.cabina.sc.empty":
    "Nessuno scenario: sposta la linea, dagli un nome e salvalo, poi salvane un secondo per confrontarli.",
  "work.cabina.sc.cut": "dopo {n}",
  "work.cabina.sc.delete": "Elimina lo scenario {name}",
  "work.cabina.sc.current": "Linea attuale",
  "work.cabina.sc.a": "Scenario A",
  "work.cabina.sc.b": "Scenario B",
  "work.cabina.sc.pick": "Scegli uno scenario",
  "work.cabina.cmp.caption": "Confronto tra due scenari",
  "work.cabina.cmp.metric": "Misura",
  "work.cabina.cmp.cut": "Linea di taglio",
  "work.cabina.cmp.inside": "Richieste dentro",
  "work.cabina.cmp.outside": "Richieste fuori",
  "work.cabina.cmp.diff": "Solo in questo scenario",
  "work.cabina.cmp.onlyHere": "dentro solo qui: {keys}",

  // Pacchetto della seduta
  "work.cabina.pack.title": "Pacchetto della seduta",
  "work.cabina.pack.recap": "Valutazioni, requisiti e posizione di ogni punto, da stampare",
  "work.cabina.pack.print": "Stampa il pacchetto",
  "work.cabina.pack.minutes": "Genera verbale",
  "work.cabina.pack.minutesCreated": "Verbale creato in Knowledge e collegato a {linked} richieste decise.",
  "work.cabina.pack.minutesExists": "Il verbale c'era già: collegate {linked} richieste decise.",
  "work.cabina.pack.caption": "Ordine del giorno di {title}",
  "work.cabina.pack.amount": "Importo",
  "work.cabina.pack.position": "Posizione",
  "work.cabina.pack.reviews": "Valutazioni",
  "work.cabina.pack.requirements": "Requisiti",
  "work.cabina.pack.outcome": "Decisione",
  "work.cabina.pack.pending": "da decidere",
  "work.cabina.pack.noReviews": "nessuna valutazione",
  "work.cabina.pack.reviewOpen": "in corso",
  "work.cabina.pack.reqOf": "{done} verificati su {total}",
  "work.cabina.pack.total": "Totale",
  "work.cabina.pack.printHead": {
    one: "{count} punto all'ordine del giorno · {total}",
    other: "{count} punti all'ordine del giorno · {total}",
  },

  // Con una campagna chi entra lo decide la gara
  "work.cabina.race.decides": "Chi entra lo decide «{campaign}», ancora aperta.",
  "work.cabina.race.decided": "Chi entra lo ha deciso «{campaign}».",
  "work.cabina.race.provisional": "Gli importi sono proposte: valgono dalla chiusura.",
  "work.cabina.race.fund": "Da dividere · {fund}",
  "work.cabina.race.envelope": "Da dividere",
  "work.cabina.race.inside": { one: "A {count} richiesta", other: "A {count} richieste" },
  "work.cabina.race.left": "Restano",
  "work.cabina.race.overCount": "Oltre il budget",
  "work.cabina.race.notNow": "Non ora",
  "work.cabina.race.open": "Apri la campagna",
  "work.cabina.race.col": "Dalla campagna",
  "work.cabina.race.of": "su {asked}",
  "work.cabina.race.over": "oltre il budget",
  "work.cabina.race.paid": "La paga {who}",
  "work.cabina.race.out": "Fuori dalla campagna",
  "work.cabina.race.ranking": "Graduatoria",
  "work.cabina.race.orderMandatory":
    "Ordine: prima gli obblighi normativi, poi il punteggio della scorecard; a parità, la scadenza più vicina. Le posizioni forzate a mano restano finché non si torna all'ordine automatico.",
  "work.cabina.race.order":
    "Ordine: il punteggio della scorecard; a parità, la scadenza più vicina. Le posizioni forzate a mano restano finché non si torna all'ordine automatico.",
  "work.cabina.race.capacityHelp":
    "Carico delle richieste che ottengono budget dalla campagna più il resto del piano, sulla capacità settimanale di ogni team. Tocca un team per vedere chi lo occupa.",
} satisfies Source;
