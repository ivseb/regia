import { currentSteps } from "../avvioPassi";
// Striscia «Inizia da qui» per l'amministratore, su una riga in Configurazione e tra le cose «Da sapere» di «Da fare»: resta finché i passi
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
  // Il riquadro sta solo dove si configura (Configurazione, tranne «Inizia da qui» stessa): in «Da fare» è tra le
  // cose «Da sapere», nelle altre pagine il lavoro viene prima e la guida si apre da Configurazione.
  const dove =
    path === "/configurazione" || (path.startsWith("/configurazione/") && !path.startsWith("/configurazione/avvio"));
  if (!admin && (path === "/" || path === "/da-fare") && me.active_tenant?.config?.length) return <TaskHint me={me} />;
  if (!admin || !dove) return null;
  return <Strip me={me} />;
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

/** La guida da mostrare a chi amministra (null quando è finita, chiusa o nascosta). In «Da fare» sta in «Da sapere». */
export function useAvvio(me: Me | undefined): { done: number; total: number; hide: () => void } | null {
  const perms = me?.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  const [hidden, hide] = useHidden(me?.active_tenant?.member_id ?? "");
  const state = useQuery({ queryKey: ["avvio"], queryFn: avvioApi.state, staleTime: 60_000, enabled: admin });
  const s = state.data && currentSteps(me, state.data);
  // Con tutti i passi fatti la striscia sparisce da sola; la guida resta in Configurazione.
  if (!admin || !s || s.closed || hidden || s.done === s.total) return null;
  return { done: s.done, total: s.total, hide };
}

function TaskHint({ me }: { me: Me }) {
  const t = useT();
  const active = me.active_tenant!;
  const tasks = useQuery({
    queryKey: ["avvio", "incarichi", active.tenant_id, active.member_id],
    queryFn: avvioApi.tasks,
    staleTime: 30_000,
    retry: false,
  });
  const count = tasks.data?.items.filter((task) => task.state === "open").length;
  if (!count) return null;
  return (
    <Link
      to="/configurazione"
      className="inline-flex min-h-11 items-center gap-2 px-4 font-semibold text-accent underline md:px-7"
    >
      {t("guidaAvvio.myTasks")} ({count})
    </Link>
  );
}

function Strip({ me }: { me: Me }) {
  const t = useT();
  const s = useAvvio(me);
  if (!s) return null;
  const hide = s.hide;
  return (
    <div
      role="note"
      className="flex flex-wrap items-center gap-x-4 gap-y-0 border-b border-hair bg-sel/40 px-4 py-0.5 md:px-7"
      data-testid="avvio-striscia"
    >
      <span className="text-[13px]">{t("configurazione.avvio.striscia.testo", { done: s.done, total: s.total })}</span>
      <Link
        to="/configurazione/avvio"
        className="touch-44 inline-flex items-center text-[13px] font-semibold text-accent underline"
      >
        {t("configurazione.avvio.striscia.apri")}
      </Link>
      <Link
        to="/configurazione/avvio"
        search={{ tab: "guida" }}
        className="touch-44 inline-flex items-center text-[13px] text-accent underline"
      >
        {t("guidaAvvio.return")}
      </Link>
      <button className="btn btn-quiet text-[13px]" onClick={hide}>
        {t("accordatura.c.avvio.nonMostrare")}
      </button>
    </div>
  );
}
