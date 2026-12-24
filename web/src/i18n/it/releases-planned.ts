// Portare avanti un rilascio pianificato (web/src/pages/devsecops/PlannedRelease.tsx; server: devsecops/plans_manual.go):
// il prossimo passo, la modifica sul posto e la registrazione a mano, senza pipeline.
import type { Source } from "../types";

export default {
  "releases.pianificato.a_mano": "Dichiarato a mano da {nome} il {quando}: {motivo}",
  "releases.pianificato.note_a_mano": "Dichiarato a mano da {nome} il {quando}, senza pipeline: {motivo}",
  "releases.pianificato.manual_label": "Dichiarato a mano",
  "releases.pianificato.source_manual":
    "Registrato a mano in {ambiente}, uscito il {data}: non è arrivato da una pipeline.",
  "releases.pianificato.no_change":
    "Manca il change o la richiesta: senza, il gate non sa a quale change legare il rilascio e la certificazione non si può generare.",
  "releases.pianificato.no_change_manually": "Nessun change indicato.",

  "releases.pianificato.passo.titolo": "Prossimo passo",
  "releases.pianificato.passo.change":
    "Manca il change: scegli il change o la richiesta del rilascio con «Scegli il change». Senza, il gate non sa che cosa autorizza il rilascio e la certificazione non si genera.",
  "releases.pianificato.passo.change_others":
    "Manca il change o la richiesta del rilascio: lo sceglie chi ha il ruolo Release manager. Per averlo chiedi a {nomi}.",
  "releases.pianificato.passo.choose_change": "Scegli il change",
  "releases.pianificato.passo.authorize":
    "Il change {numero} non è ancora autorizzato (fase «{fase}»): lo porta in autorizzazione {chi}. Se il gate di {ambiente} chiede il change autorizzato, senza autorizzazione il rilascio non esce.",
  "releases.pianificato.passo.chi_change_manager": "il change manager, {nomi}",
  "releases.pianificato.passo.il_change_manager": "il change manager",
  "releases.pianificato.passo.in_authorization":
    "Il change {numero} è in autorizzazione: aspetta la decisione di {chi}.",
  "releases.pianificato.passo.who_approves": "chi approva i change",
  "releases.pianificato.passo.manca":
    "Al change mancano ancora {cosa}: si scrivono nella scheda del change, prima di chiedere l'autorizzazione.",
  "releases.pianificato.passo.manca.window": "la finestra dell'intervento",
  "releases.pianificato.passo.manca.rollback": "la strategia di rollback",
  "releases.pianificato.passo.open_change": "Apri il change {numero}",
  "releases.pianificato.passo.pipeline":
    "Si aspetta la versione {versione} in {ambiente}: il rilascio avanza da solo quando la pipeline la dichiara.",
  "releases.pianificato.passo.no_pipeline":
    "Se per questa applicazione non c'è una pipeline, registra a mano che la versione è uscita con «Registra a mano».",
  "releases.pianificato.passo.certify": "Regia ha ricevuto la versione: prepara la certificazione del change {numero}.",
  "releases.pianificato.passo.prepara": "Prepara la certificazione",

  "releases.pianificato.modifica.open": "Modifica",
  "releases.pianificato.modifica.aiuto":
    "Cambia la versione, la data prevista, il change o la richiesta. La modifica resta nel registro di audit.",
  "releases.pianificato.modifica.salva": "Salva le modifiche",

  "releases.pianificato.registra.open": "Registra a mano",
  "releases.pianificato.registra.aiuto":
    "Registri che la versione {versione} è uscita in {ambiente} senza una pipeline. Passa dal gate di rilascio come farebbe la pipeline, e il rilascio resta segnato «dichiarato a mano», con il tuo nome e il motivo.",
  "releases.pianificato.registra.pipeline_alert": {
    one: "Attenzione: questa applicazione ha già ricevuto {count} rilascio da una pipeline (servizio {servizio}, l'ultimo il {data}). La registrazione a mano non sostituisce la pipeline: usala solo se questa versione non ci è passata.",
    other:
      "Attenzione: questa applicazione ha già ricevuto {count} rilasci da una pipeline (servizio {servizio}, l'ultimo il {data}). La registrazione a mano non sostituisce la pipeline: usala solo se questa versione non ci è passata.",
  },
  "releases.pianificato.registra.quando": "Uscita il",
  "releases.pianificato.registra.servizio": "Servizio",
  "releases.pianificato.registra.choose_service": "Scegli il servizio",
  "releases.pianificato.registra.motivo": "Perché lo registri a mano",
  "releases.pianificato.registra.reason_example":
    "Es.: installata a mano dal fornitore, l'applicazione non ha una pipeline",
  "releases.pianificato.registra.gate": "Se il gate di rilascio è rosso, la registrazione è rifiutata con i motivi.",
  "releases.pianificato.registra.conferma": "Registra il rilascio",
  "releases.pianificato.registra.in_progress": "Registrazione…",
  "releases.pianificato.registra.app_needed":
    "Per registrarlo a mano serve l'applicazione: questo rilascio indica solo lo spazio del team.",
} satisfies Source;
