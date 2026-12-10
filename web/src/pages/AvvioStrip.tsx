// Striscia «Inizia da qui» per l'amministratore, su una riga, in Configurazione e in «Da fare»: resta finché i passi
// non sono tutti fatti e poi sparisce da sola (la guida si può richiudere o riaprire dalla pagina). Lo stato lo calcola il server.
import { useState } from "react";
import { Link, useRouterState } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { avvioApi } from "../avvioApi";
import type { Me } from "../api";
import { useT } from "../i18n/react";

export function AvvioStrip({ me }: { me: Me }) {
  const perms = me.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  const path = useRouterState({ select: (s) => s.location.pathname });
  // Il riquadro sta solo dove si configura (Configurazione, tranne «Inizia da qui» stessa) e in «Da fare»: nelle
  // altre pagine il lavoro viene prima e la guida si apre da Configurazione.
  const dove = path === "/da-fare" || path === "/configurazione" || (path.startsWith("/configurazione/") && !path.startsWith("/configurazione/avvio"));
  if (!admin || !dove) return null;
  return <Strip member={me.active_tenant?.member_id ?? ""} />;
}

/** «Non mostrare più»: la scelta si ricorda per persona (su questo browser); la checklist resta in Configurazione → Inizia da qui. */
function useHidden(member: string): [boolean, () => void] {
  const key = `regia.avvio.striscia.nascosta.${member}`;
  const [hidden, setHidden] = useState(() => {
    try {
      return localStorage.getItem(key) === "1";
    } catch {
      return false;
    }
  });
  return [
    hidden,
    () => {
      setHidden(true);
      try {
        localStorage.setItem(key, "1");
      } catch {
        /* non ricordata */
      }
    },
  ];
}

function Strip({ member }: { member: string }) {
  const t = useT();
  const [hidden, hide] = useHidden(member);
  const state = useQuery({ queryKey: ["avvio"], queryFn: avvioApi.state, staleTime: 60_000 });
  const s = state.data;
  // Con tutti i passi fatti la striscia sparisce da sola; la guida resta in Configurazione.
  if (!s || s.closed || hidden || s.done === s.total) return null;
  return (
    <div role="note" className="flex flex-wrap items-center gap-x-4 gap-y-0 border-b border-hair bg-sel/40 px-4 py-0.5 md:px-7" data-testid="avvio-striscia">
      <span className="text-[13px]">{t("configurazione.avvio.striscia.testo", { done: s.done, total: s.total })}</span>
      <Link to="/configurazione/avvio" className="touch-44 inline-flex items-center text-[13px] font-semibold text-accent underline">
        {t("configurazione.avvio.striscia.apri")}
      </Link>
      <button className="btn btn-quiet text-[13px]" onClick={hide}>
        {t("accordatura.c.avvio.nonMostrare")}
      </button>
    </div>
  );
}
