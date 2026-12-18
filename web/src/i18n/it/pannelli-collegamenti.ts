// Configurazione → Collegamenti: eventi, segnali che arrivano, azioni (pages/devsecops/Collegamenti.tsx).
import type { Source } from "../types";

export default {
  "pannelli.col.titolo": "Collegamenti delle pipeline",
  "pannelli.col.intro":
    "La pipeline racconta a Regia che cosa succede. Va bene qualunque strumento: i nomi di rami, ambienti e versioni restano i suoi.",
  "pannelli.col.che_arriva": "Che cosa arriva, per applicazione",
  "pannelli.col.che_arriva.nota": "Ciò che non arriva si vede come mancante, mai come «a posto».",
  "pannelli.col.vuoto": "Non arriva ancora niente: collega la prima pipeline.",
  "pannelli.col.arriva": "arriva",
  "pannelli.col.non_arriva": "non arriva",
  "pannelli.col.non_serve": "non serve",
  "pannelli.col.ultimo": "L'ultimo è del {day}",
  "pannelli.col.seg.branches": "Rami",
  "pannelli.col.seg.pipelines": "Pipeline",
  "pannelli.col.seg.scans": "Analisi",
  "pannelli.col.seg.findings": "Rilievi nel codice",
  "pannelli.col.seg.releases": "Versioni",
  "pannelli.col.seg.installations": "Installazioni",
  "pannelli.col.eventi": "Gli eventi",
  "pannelli.col.eventi.nota":
    "Se ne manda quanti se ne vuole: ognuno accende una parte, e gli altri pannelli funzionano lo stesso.",
  "pannelli.col.quando": "Quando succede",
  "pannelli.col.evento": "Evento",
  "pannelli.col.accende": "Dove si vede",
  "pannelli.col.esempio": "Vedi l'esempio",
  "pannelli.col.con_comando": "Con il comando",
  "pannelli.col.con_chiamata": "Oppure con una chiamata",
  "pannelli.col.ev.branches": "Si apre, si aggiorna o si chiude un ramo",
  "pannelli.col.ev.branches.nota":
    "Anche una pull request. Con GitHub e Gitea può arrivare da sola, con un connettore.",
  "pannelli.col.ev.checks": "Parte o finisce una pipeline",
  "pannelli.col.ev.checks.nota": "Con le sue fasi, se ci sono. I nomi sono quelli della pipeline.",
  "pannelli.col.ev.vulns": "Finisce un'analisi delle vulnerabilità",
  "pannelli.col.ev.vulns.nota": "Di un ramo o di una versione. Regia la confronta con la destinazione del ramo.",
  "pannelli.col.ev.findings": "Si trova un segreto o un errore nel codice",
  "pannelli.col.ev.findings.nota":
    "Segreti, errori nel codice, configurazioni, licenze, in formato SARIF. Il valore di un segreto non si manda mai.",
  "pannelli.col.ev.updates": "Un robot propone un aggiornamento",
  "pannelli.col.ev.updates.nota": "Renovate, Dependabot o un altro strumento, con le proposte aperte e quelle in coda.",
  "pannelli.col.ev.releases": "Nasce una versione",
  "pannelli.col.ev.releases.nota": "Anche solo candidata. Il change può essere provvisorio e cambiare numero dopo.",
  "pannelli.col.ev.deployments": "Una versione viene approvata, installata o tolta",
  "pannelli.col.ev.deployments.nota":
    "Approvata e installata sono due eventi. Va bene anche per un ambiente temporaneo.",
  "pannelli.col.ev.junit": "Finiscono le prove automatiche",
  "pannelli.col.ev.junit.nota": "Con il file JUnit che quasi tutti gli strumenti sanno scrivere.",
  "pannelli.col.ev.lifecycles": "Serve dire quali sono le tappe",
  "pannelli.col.ev.lifecycles.nota":
    "Solo quando un passaggio non lascia traccia negli altri eventi, come l'approvazione di uno store.",
  "pannelli.col.come": "Come si collega",
  "pannelli.col.come.comando": "Un comando",
  "pannelli.col.come.comando.t":
    "regia-ci riconosce da solo GitHub Actions, Gitea Actions, GitLab CI, Jenkins, Azure DevOps, Bitbucket Pipelines e CircleCI.",
  "pannelli.col.come.chiamata": "Una chiamata",
  "pannelli.col.come.chiamata.t": "Per tutto il resto basta una richiesta HTTP: Argo CD, Flux, TeamCity, uno script.",
  "pannelli.col.come.connettore": "Un connettore",
  "pannelli.col.come.connettore.t":
    "Per GitHub, GitLab e Gitea Regia può anche leggere da sola. Produce gli stessi eventi.",
  "pannelli.col.vai.prepara": "Prepara le vulnerabilità, applicazione per applicazione",
  "pannelli.col.vai.token": "Crea un token per la pipeline",
  "pannelli.col.vai.ambienti": "Ambienti e rami",
  "pannelli.col.vai.politica": "Controlli richiesti prima di un rilascio",
  "pannelli.col.vai.azioni": "Scegli le azioni consentite",
  "pannelli.col.indice.d":
    "Che cosa le pipeline raccontano a Regia, che cosa manca e quali azioni si possono chiedere.",
  "pannelli.col.indice.k":
    "pipeline eventi collegare github gitlab gitea jenkins azure argo webhook regia-ci token azioni",
  "pannelli.col.chi_segue": "Chi la segue",
  "pannelli.col.azioni": "Le azioni, da Regia verso i repository",
  "pannelli.col.azioni.nota":
    "Regia coordina, il repository esegue con i suoi permessi e le sue regole. Nessuna è obbligatoria: si può lavorare sempre anche fuori da Regia, e i pannelli si aggiornano lo stesso.",
  "pannelli.col.chi_esegue": "Chi la esegue",
  "pannelli.col.chi_chiede": "Chi può chiederla",
  "pannelli.col.esegue.pipeline": "La pipeline del repository",
  "pannelli.col.esegue.renovate": "Renovate",
  "pannelli.col.esegue.ci": "Il sistema di pipeline",
  "pannelli.col.esegue.git": "La piattaforma del repository",
  "pannelli.col.chiede.segue": "Chi segue l'applicazione",
  "pannelli.col.chiede.a_parte": "Il responsabile dell'applicazione, o chi ha il permesso a parte",
  "pannelli.col.azioni.fuori":
    "L'installazione in produzione resta fuori: la fa chi ha il compito di installare. Regia avvia azioni su GitHub, Gitea e GitLab; altrove, al posto del pulsante, c'è il collegamento per farlo lì.",
} satisfies Source;
