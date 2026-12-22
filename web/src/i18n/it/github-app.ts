// GitHub App con un clic (pages/devsecops/GitHubApp.tsx): creazione con il manifest, installazione, App «azioni».
import type { Source } from "../types";

export default {
  "github.app.wizard.title": "Collega GitHub con una App (consigliato)",
  "github.app.wizard.intro":
    "Regia prepara per te su GitHub una App in sola lettura: niente chiavi da copiare. I permessi sono i minimi e la credenziale si rinnova da sola.",
  "github.app.wizard.step1": "Scrivi l'account o l'organizzazione GitHub dei repository.",
  "github.app.wizard.step2": "Su GitHub controlla nome e permessi e premi «Create GitHub App».",
  "github.app.wizard.step3":
    "GitHub ti chiede su quali repository installarla: scegli quelli delle applicazioni. Poi torni qui e Regia è collegata.",
  "github.app.wizard.owner": "Account o organizzazione GitHub",
  "github.app.wizard.ownerPh": "per esempio acme",
  "github.app.wizard.ownerHelp": "È il nome che compare negli indirizzi dei repository: github.com/<nome>/…",
  "github.app.wizard.ownerType": "Che cos'è",
  "github.app.wizard.ownerAuto": "Lo scopre Regia",
  "github.app.wizard.ownerOrg": "Un'organizzazione",
  "github.app.wizard.ownerUser": "Il mio account personale",
  "github.app.wizard.more": "Altre opzioni",
  "github.app.wizard.name": "Nome dell'integrazione in Regia",
  "github.app.wizard.baseUrl": "Indirizzo di GitHub",
  "github.app.wizard.baseUrlHelp":
    "Lascia https://api.github.com per github.com; per GitHub Enterprise Server scrivi l'indirizzo dell'istanza.",
  "github.app.wizard.manual": "Preferisci inserire a mano App ID, chiave o un token?",
  "github.app.wizard.go": "Crea la App su GitHub",
  "github.app.perms.title": "Permessi che la App chiede",
  "github.app.perms.read":
    "In sola lettura: Metadata, Contents, Deployments, Checks, Pull requests, Actions, Commit statuses. Nessun permesso di scrittura.",
  "github.app.perms.actions":
    "In scrittura: Actions (avviare i workflow), Contents e Pull requests (aprire le pull request), Workflows (proporre i file in .github/workflows). In lettura: Metadata.",
  "github.app.read.pendingTitle": "La App è creata ma non è ancora installata",
  "github.app.read.pendingText":
    "Finché non la installi sui repository Regia non legge niente da GitHub. Installala e torna qui: il collegamento si completa da solo.",
  "github.app.read.install": "Installa la App su GitHub",
  "github.app.read.tokenTitle": "Questa integrazione usa un token",
  "github.app.read.tokenText":
    "Con una GitHub App i permessi sono i minimi, la credenziale si rinnova da sola e nessuna persona presta il proprio account. Il token resta in uso finché la App non è installata.",
  "github.app.read.switch": "Passa alla GitHub App",
  "github.app.actions.title": "App per le azioni (facoltativa)",
  "github.app.actions.why":
    "Serve solo se vuoi che Regia avvii nel CI «Rilancia l'analisi» e «Prepara la correzione» e apra le pull request di adozione e di Renovate. Ha permessi di scrittura: installala solo sui repository scelti. La App di lettura resta separata.",
  "github.app.actions.create": "Crea la App per le azioni",
  "github.app.actions.pendingText":
    "La App per le azioni è creata. Installala solo sui repository su cui Regia può avviare le azioni.",
  "github.app.actions.install": "Installala sui repository scelti",
  "github.app.actions.ready": "Installata",
  "github.app.actions.repos": "Cambia i repository",
  "github.app.actions.remove": "Scollega",
  "github.app.actions.removeConfirm": "Scollega la App per le azioni",
  "github.app.actions.details": "Permessi e funzionamento",
  "github.app.actions.detailsText":
    "Le azioni del catalogo senza un token proprio partono con questa App; le pull request di adozione e di Renovate le apre questa App, la lettura resta alla App di lettura. Scollegarla non la cancella da GitHub: per toglierla del tutto disinstallala là.",
  "github.app.return.readOk": "GitHub è collegato con la App",
  "github.app.return.readNext":
    "Ora associa i repository alle applicazioni (scheda Repository) e prova la connessione.",
  "github.app.return.actionsOk": "La App per le azioni è installata",
  "github.app.return.actionsNext":
    "Ora la sicurezza può approvare i file dei workflow nelle azioni consentite: le azioni senza un token proprio partiranno con questa App.",
  "github.app.return.error": "Il collegamento con GitHub non è riuscito",
  "github.app.return.close": "Chiudi",
} satisfies Source;
