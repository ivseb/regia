import { TabRail } from "./TabRail";
// Schede delle voci di menu che riuniscono più pagine (menu snello, nav.ts): «Portafoglio» con
// Portafoglio, Campagne, Programmi e Comitati; «Cruscotto» con Monitoraggio e Indicatori; «Finanza» con il budget delle richieste e quello per area; «DevSecOps» con i suoi cinque
// pannelli; «Rischi e conformità» con Rischi, Conformità, Privacy e lo Spazio
// dell'auditor. Le schede sono le stesse
// pagine del menu completo (navPages), con gli stessi permessi e moduli: una pagina che il menu non
// raggiunge non ha la sua scheda. Con una sola pagina raggiungibile le schede non compaiono.
import { Fragment, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { Link, useRouterState } from "@tanstack/react-router";
import { DASHBOARD_TABS, DEVSECOPS_TABS, GRC_TABS, RILASCI_TABS, navPages, type NavItem } from "../nav";
import { useMe } from "../shell";
import { useTypeNames } from "../api/typesApi";
import { useT } from "../i18n/react";
import { Altro } from "./tidy";

const under = (path: string, base: string) => path === base || path.startsWith(base + "/");

/**
 * Per i link delle schede la cui prima voce toglie `tab` dall'indirizzo: senza, il router la considera la pagina
 * attuale anche quando è aperta un'altra scheda, e se ne vedono due evidenziate.
 */
export const subTabActive = { explicitUndefined: true };

/** La classe di una scheda di sezione dentro la riga delle pagine (`sub` di PageTabs). */
export const subTabClass = (on: boolean) =>
  `touch-44 inline-flex shrink-0 items-center whitespace-nowrap pb-2 no-underline ${on ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`;

/**
 * `labels`: il nome della scheda quando non è quello della voce del menu completo (Da decidere).
 * `sub`: le schede di sezione della pagina aperta (un role="tablist" con classi subTabClass). Stanno nella stessa riga,
 * subito dopo il nome della pagina: una sola riga di schede invece di due.
 */
function PageTabs({
  paths,
  label,
  labels = {},
  sub,
}: {
  paths: string[];
  label: string;
  labels?: Record<string, string>;
  sub?: ReactNode;
}) {
  const me = useMe();
  const tn = useTypeNames();
  const path = useRouterState({ select: (s) => s.location.pathname });
  const nav = useRef<HTMLElement>(null);
  const pages = me.data ? navPages(me.data, {}, tn) : [];
  const tabs = paths.map((p) => pages.find((it) => it.to === p)).filter((it): it is NavItem => !!it);
  // Su desktop la riga è una sola: se con le schede di sezione non ci sta, le pagine sorelle passano in
  // «Altro» in fondo, dall'ultima (Conformità a 1440). Cambiando larghezza si riparte da zero e si rimisura.
  const [via, setVia] = useState(0);
  const sorelle = tabs.filter((it) => !under(path, it.to!)).reverse();
  useLayoutEffect(() => {
    const n = nav.current;
    if (!n || !sub || getComputedStyle(n).flexWrap !== "wrap") return;
    const kids = [...n.children] as HTMLElement[];
    // Le schede sono allineate in basso: va a capo se il fondo di una sta più in giù di quello della prima.
    const bottom = (k: HTMLElement) => k.offsetTop + k.offsetHeight;
    const capo = kids.some((k) => bottom(k) > bottom(kids[0]) + 4);
    if (capo && via < sorelle.length) setVia(via + 1);
  });
  useEffect(() => {
    const n = nav.current;
    if (!n || !sub || typeof ResizeObserver !== "function") return;
    let w = n.clientWidth;
    const ro = new ResizeObserver(() => {
      if (n.clientWidth !== w) {
        w = n.clientWidth;
        setVia(0);
      }
    });
    ro.observe(n);
    return () => ro.disconnect();
  }, [sub]);
  useEffect(() => setVia(0), [path]);
  const nascoste = new Set(sub ? sorelle.slice(0, via).map((it) => it.to) : []);
  // Su telefono e tablet la riga scorre con le frecce. Su desktop può andare a capo.
  const row =
    "flex items-end gap-x-5 overflow-x-auto border-b border-hair px-4 md:px-7 xl:flex-wrap xl:overflow-visible";
  if (tabs.length < 2)
    return sub ? (
      <TabRail>
        <nav aria-label={label} ref={nav} className={row}>
          {sub}
        </nav>
      </TabRail>
    ) : null;
  // La scheda attiva è quella col percorso più lungo che contiene la pagina (/devsecops contiene /devsecops/metrics).
  const current = tabs.filter((it) => under(path, it.to!)).sort((a, b) => b.to!.length - a.to!.length)[0];
  return (
    <TabRail>
      <nav aria-label={label} ref={nav} className={row}>
        {tabs.map((it, i) => {
          if (nascoste.has(it.to)) return null;
          const active = it === current;
          const open = active && !!sub;
          return (
            <Fragment key={it.to}>
              <Link
                to={it.to!}
                aria-current={active ? "page" : undefined}
                // Il Link marcherebbe da solo /devsecops attiva anche su /devsecops/metrics: decide `current`.
                activeOptions={{ exact: true, includeSearch: false }}
                className={`touch-44 inline-flex shrink-0 items-center whitespace-nowrap pb-2 no-underline ${
                  open
                    ? "text-[12.5px] font-semibold text-muted hover:text-fg"
                    : active
                      ? "border-b-2 border-fg font-semibold text-fg"
                      : "text-muted hover:text-fg"
                } ${sub && i > 0 ? "border-l border-hair pl-5" : ""}`}
              >
                {labels[it.to!] ?? it.label}
                {open && <span aria-hidden="true">:</span>}
              </Link>
              {open && sub}
            </Fragment>
          );
        })}
        {nascoste.size > 0 && (
          <span className="flex shrink-0 items-center border-l border-hair pb-1 pl-3" data-testid="schede-altro">
            <Altro quieto>
              {tabs
                .filter((it) => nascoste.has(it.to))
                .map((it) => (
                  <Link key={it.to} to={it.to!} className="no-underline">
                    {labels[it.to!] ?? it.label}
                  </Link>
                ))}
            </Altro>
          </span>
        )}
      </nav>
    </TabRail>
  );
}

/** Schede del portafoglio: Portafoglio, Campagne (la campagna annuale di demand), Programmi e Comitati. */
export function PortfolioTabs() {
  const t = useT();
  return (
    <PageTabs
      paths={["/control-room", "/campaigns", "/portal/programs", "/governance"]}
      label={t("shell.menu.portfolio")}
      labels={{ "/control-room": t("shell.menu.portfolio"), "/governance": t("portfolio.tab.committees") }}
    />
  );
}

/** Schede del cruscotto: Cruscotto, Monitoraggio per eccezione e Indicatori. */
export function DashboardTabs() {
  const t = useT();
  return <PageTabs paths={DASHBOARD_TABS} label={t("shell.nav.dashboard")} />;
}

/** Schede di finanza e budget: Finanza (con finance.read) e l'albero dei budget. */
export function FinanceTabs({ sub }: { sub?: ReactNode } = {}) {
  const t = useT();
  return (
    <PageTabs
      sub={sub}
      paths={["/finance", "/budget"]}
      label={t("shell.nav.finance")}
      labels={{ "/finance": t("portfolio.tab.requests"), "/budget": t("portfolio.tab.areas") }}
    />
  );
}

/** Schede di DevSecOps: Vista d'insieme, Sviluppo, Ambienti, Vulnerabilità. */
export function DevsecopsTabs() {
  const t = useT();
  const path = useRouterState({ select: (s) => s.location.pathname });
  // Mappa, Applicazioni, Pipeline e Test di sicurezza sono voci di menu: qui stanno solo i dettagli tecnici.
  if (path !== "/devsecops" && !DEVSECOPS_TABS.some((x) => x !== "/devsecops" && under(path, x))) return null;
  return <PageTabs paths={DEVSECOPS_TABS} label={t("fleet.nav.details")} />;
}

/** Schede dei rilasci: l'elenco con i pannelli e il calendario. */
export function ReleasesTabs() {
  const t = useT();
  return <PageTabs paths={RILASCI_TABS} label={t("shell.nav.rilasci")} labels={{ "/releases": t("panels.rilasci") }} />;
}

/** Schede di Rischi e conformità, secondo i permessi: Rischi e incidenti, Conformità, Privacy, Spazio dell'auditor. */
export function GrcTabs({ sub }: { sub?: ReactNode } = {}) {
  const t = useT();
  return <PageTabs sub={sub} paths={GRC_TABS} label={t("shell.colors.section.grc")} />;
}
