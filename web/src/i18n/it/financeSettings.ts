// Impostazioni della Finanza: CostCategories.tsx, FundingSources.tsx, ExchangeRates.tsx, AlertSettings.tsx.
import type { Source } from "../types";

export default {
  "financeSettings.code": "Codice nei fogli importati",
  "financeSettings.categories": "Per che cosa si spende",
  "financeSettings.categoriesHelp":
    "Sono le voci che si scelgono scrivendo un budget o registrando una fattura. Una voce disattivata resta dov'è già usata.",
  "financeSettings.nature": "Tipo di spesa",
  "financeSettings.sourcing": "Da chi arriva",
  "financeSettings.sourcing.internal": "Persone interne",
  "financeSettings.sourcing.external": "Fornitori",
  "financeSettings.addCategory": "Aggiungi una voce di spesa",
  "financeSettings.sources": "Chi mette i soldi",
  "financeSettings.sourcesHelp":
    "Serve solo se i fondi arrivano da più parti, per esempio un bando o la capogruppo: ogni voce di un budget può dire da quale.",
  "financeSettings.addSource": "Aggiungi una fonte",
  "financeSettings.currencies": "Altre valute",
  "financeSettings.currenciesNone":
    "Tutto si conta in {currency}. Per registrare una spesa in un'altra valuta aggiungi prima il suo cambio.",
  "financeSettings.currenciesUsed":
    "Tutto si conta in {currency}. Ogni spesa usa il cambio valido alla sua data e lo conserva: i costi già registrati non cambiano.",
  "financeSettings.from": "Vale dal",
  "financeSettings.worth": "Quanto vale 1",
  "financeSettings.rate": "1 {currency} in {base}",
  "financeSettings.rateBad": "Scrivi un numero maggiore di zero, per esempio 0,92.",
  "financeSettings.addRate": "Aggiungi un cambio",
  "financeSettings.alerts": "Avvisi e Portafoglio",
  "financeSettings.thresholds": "Avvisa quando si è speso (in %)",
  "financeSettings.thresholdsHelp":
    "Una o più percentuali del budget, separate da una virgola. Conta ciò che è speso e ciò che è ordinato; l'avviso arriva a chi guida il progetto, allo sponsor e al referente di business.",
  "financeSettings.thresholdsBad": "Scrivi percentuali intere da 1 a 200, separate da una virgola.",
  "financeSettings.basis": "Il Portafoglio confronta le richieste con",
  "financeSettings.basis.residual": "I soldi ancora liberi",
  "financeSettings.basis.envelope": "Tutto il budget dell'anno",
  "financeSettings.hours": "Le ore registrate contano come",
} satisfies Source;
