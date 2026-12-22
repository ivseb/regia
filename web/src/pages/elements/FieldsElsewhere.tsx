// Pannello «Campi» vuoto per i tipi con una scheda propria: rischio,
// incidente, fornitore, controllo, evidenza, BIA e prova di resilienza non hanno campi personalizzati
// ma i loro dati stanno in una scheda della pagina. Al posto di «Nessun campo per questo tipo.» il
// pannello dice dove sono e ci porta; per il rischio apre anche il modulo «Valuta e tratta».
import { Link } from "@tanstack/react-router";
import { tr, type Key } from "../../i18n/core";
import { RISK_FORM_HASH, announceRemedy } from "../../components/Remedy";

/** Il testo del pannello e l'etichetta della scheda (come in ElementPage, tabsFor) per tipo. */
const ALTROVE: Record<string, { text: Key; tab: Key }> = {
  risk: { text: "fields.elsewhere.altrove.risk", tab: "work.elementpage.tabDetails" },
  incident: { text: "fields.elsewhere.altrove.incident", tab: "work.elementpage.tabDetails" },
  ict_provider: { text: "fields.elsewhere.altrove.ict_provider", tab: "work.elementpage.tabDetails" },
  control: { text: "fields.elsewhere.altrove.control", tab: "work.elementpage.tabCompliance" },
  evidence: { text: "fields.elsewhere.altrove.evidence", tab: "work.elementpage.tabEvidence" },
  bia: { text: "fields.elsewhere.altrove.bia", tab: "continuity.biaSection.title" },
  resilience_test: { text: "fields.elsewhere.altrove.resilience_test", tab: "continuity.test.title" },
};

/** Il tipo ha i suoi dati in una scheda: il pannello vuoto lo dice invece di «Nessun campo». */
export function hasDataElsewhere(type: string): boolean {
  return type in ALTROVE;
}

export function FieldsElsewhere({ type, refKey }: { type: string; refKey: string }) {
  const a = ALTROVE[type];
  if (!a) return null;
  const tab = tr(a.tab);
  return (
    <p className="m-0 flex flex-col gap-1 text-[12.5px]" data-testid="campi-altrove">
      <span className="text-muted">{tr(a.text, { tab })}</span>
      <Link
        to="/e/$key"
        params={{ key: refKey }}
        search={{ tab: "details" }}
        hash={type === "risk" ? RISK_FORM_HASH : undefined}
        className="self-start font-semibold text-accent underline"
        onClick={() => {
          if (type === "risk") announceRemedy({ kind: "risk_assessment" });
        }}
      >
        {tr("fields.elsewhere.altrove.open", { tab })}
      </Link>
    </p>
  );
}
