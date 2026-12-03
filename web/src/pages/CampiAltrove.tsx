// Pannello «Campi» vuoto per i tipi con una scheda propria (verifica per compiti, ondata 2): rischio,
// incidente, fornitore, controllo, evidenza, BIA e prova di resilienza non hanno campi personalizzati
// ma i loro dati stanno in una scheda della pagina. Al posto di «Nessun campo per questo tipo.» il
// pannello dice dove sono e ci porta; per il rischio apre anche il modulo «Valuta e tratta».
import { Link } from "@tanstack/react-router";
import { tr, type Key } from "../i18n/core";
import { RISK_FORM_HASH, announceRemedy } from "./Rimedio";

/** Il testo del pannello e l'etichetta della scheda (come in ElementPage, tabsFor) per tipo. */
const ALTROVE: Record<string, { text: Key; tab: Key }> = {
  risk: { text: "ondata2.a.campi.altrove.risk", tab: "lavoro.elementpage.tabDetails" },
  incident: { text: "ondata2.a.campi.altrove.incident", tab: "lavoro.elementpage.tabDetails" },
  ict_provider: { text: "ondata2.a.campi.altrove.ict_provider", tab: "lavoro.elementpage.tabDetails" },
  control: { text: "ondata2.a.campi.altrove.control", tab: "lavoro.elementpage.tabCompliance" },
  evidence: { text: "ondata2.a.campi.altrove.evidence", tab: "lavoro.elementpage.tabEvidence" },
  bia: { text: "ondata2.a.campi.altrove.bia", tab: "continuita.biaSection.title" },
  resilience_test: { text: "ondata2.a.campi.altrove.resilience_test", tab: "continuita.test.title" },
};

/** Il tipo ha i suoi dati in una scheda: il pannello vuoto lo dice invece di «Nessun campo». */
export function hasDataElsewhere(type: string): boolean {
  return type in ALTROVE;
}

export function CampiAltrove({ type, refKey }: { type: string; refKey: string }) {
  const a = ALTROVE[type];
  if (!a) return null;
  const tab = tr(a.tab);
  return (
    <p className="m-0 flex flex-col gap-1 text-[12.5px]" data-testid="campi-altrove">
      <span className="text-muted">{tr(a.text, { tab })}</span>
      <Link
        to="/e/$key"
        params={{ key: refKey }}
        search={{ scheda: "dettagli" }}
        hash={type === "risk" ? RISK_FORM_HASH : undefined}
        className="self-start font-semibold text-accent underline"
        onClick={() => {
          if (type === "risk") announceRemedy({ kind: "risk_assessment" });
        }}
      >
        {tr("ondata2.a.campi.altrove.apri", { tab })}
      </Link>
    </p>
  );
}
