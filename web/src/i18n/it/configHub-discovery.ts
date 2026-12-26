// Configurazione → Discovery (pages/configuration/DiscoveryConfig.tsx) e la sua voce nell'indice.
import type { Source } from "../types";

export default {
  "configHub.indice.e.discovery.t": "Discovery",
  "configHub.indice.e.discovery.d":
    "Chi può creare una Discovery e quale codice si può leggere oltre alle applicazioni.",
  "configHub.indice.e.discovery.k":
    "discovery chi può creare analisti repository codice github eccezioni accesso straordinario",
  "configHub.discovery.path": "Configurazione · Discovery",
  "configHub.discovery.open": "Impostazioni di Discovery",
  "configHub.discovery.intro":
    "Discovery funziona appena la accendi: qui non c'è niente di obbligatorio. Chi amministra può sempre crearne una.",
  "configHub.discovery.who": "Chi può creare una Discovery",
  "configHub.discovery.mode.requests": "Chi può aprire una richiesta",
  "configHub.discovery.mode.requests.d": "Chi ha un'esigenza può prima capirla meglio. Non devi scegliere nessuno.",
  "configHub.discovery.mode.chosen": "Solo chi scelgo io",
  "configHub.discovery.mode.chosen.d": "Gruppi, reparti o singole persone. Chi è invitato partecipa comunque.",
  "configHub.discovery.chosen.empty": "Non hai ancora scelto nessuno.",
  "configHub.discovery.nobody": "Così solo chi amministra può creare una Discovery.",
  "configHub.discovery.kind": "Che cosa aggiungere",
  "configHub.discovery.kind.member": "Persona",
  "configHub.discovery.kind.group": "Gruppo",
  "configHub.discovery.kind.unit": "Reparto",
  "configHub.discovery.pick": "Chi può creare",
  "configHub.discovery.add": "Aggiungi",
  "configHub.discovery.remove": "Togli",
  "configHub.discovery.removeNamed": "Togli {name}",
  "configHub.discovery.code": "Codice che non è collegato a un'applicazione",
  "configHub.discovery.code.d":
    "Discovery legge già il codice delle applicazioni collegate in Architettura, se la persona può vederle. Qui aggiungi solo le eccezioni: le può leggere chi amministra.",
  "configHub.discovery.code.list": "Repository GitHub, uno per riga",
  "configHub.discovery.code.how":
    "Scrivi organizzazione/repository se è già collegato a DevSecOps. Se è pubblico incolla l'indirizzo, per esempio https://github.com/organizzazione/repository.",
  "configHub.discovery.save": "Salva",
  "configHub.discovery.saved": "Salvato.",
  "configHub.discovery.enter": "Entrare in una Discovery a cui non partecipi",
  "configHub.discovery.enter.d":
    "Una Discovery la vede solo chi vi partecipa, nemmeno tu. Se serve davvero, fatti dare il codice da un partecipante: è in fondo alla pagina Partecipanti. L'accesso dura 15 minuti e resta nel registro con il motivo.",
  "configHub.discovery.enter.id": "Codice della Discovery",
  "configHub.discovery.enter.why": "Perché devi entrare",
  "configHub.discovery.enter.go": "Entra per 15 minuti",
} satisfies Source;
