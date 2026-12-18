// Visita guidata «La storia di una richiesta» (docs/sviluppo/visita-guidata.md). Undici passi che
// portano di pagina in pagina seguendo una richiesta vera: nella demo DEM-3 «Portale clienti B2B,
// seconda fase». Senza quella richiesta si usa la prima disponibile; senza richieste (o senza il
// dato di un passo) il fumetto spiega a parole e non cambia pagina.
//
// Il fumetto non è modale: la pagina sotto resta leggibile e usabile. A ogni passo il fuoco va sul
// titolo del fumetto (annunciato dai lettori di schermo); Esc esce, le frecce cambiano passo.
import { useEffect, useId, useRef } from "react";
import { Link, useNavigate, useRouterState } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { api, type Element, type Me } from "../api";
import { percorsoApi } from "../requestPathApi";
import { projectsApi } from "../projectsApi";
import { rilasciApi } from "../releasesApi";
import { moduleOn } from "../modules";
import { DOCS_COME_FUNZIONA } from "../help";
import { useT } from "../i18n/react";
import type { Key } from "../i18n/core";
import { goVisita, stopVisita, VISITA_STEPS, type VisitaStep } from "../visita";

/** La richiesta della demo. In un'organizzazione senza demo la chiave non c'è e si usa la prima richiesta. */
const DEMO_REQUEST = "DEM-3";

/** I dati dell'esempio: ogni campo manca se nell'organizzazione non c'è (o non si può vedere). */
export type VisitaExample = {
  request?: { key: string; title: string };
  project?: string;
  epic?: string;
  story?: string;
  release?: string;
  change?: string;
  /** DevSecOps acceso: il passo delle vulnerabilità apre il loro cruscotto. */
  vulns?: boolean;
};

/** La pagina del passo e, se serve, la parte da mettere in vista (selettore CSS). */
type Target = { path: string; search?: Record<string, string>; anchor?: string };

async function findRequest(me: Me): Promise<Element | undefined> {
  if (!moduleOn(me, "demand")) return undefined;
  try {
    const d = await api.element(DEMO_REQUEST);
    if (d.element.type === "business_request") return d.element;
  } catch {
    // non c'è: si prende la prima richiesta
  }
  try {
    const r = await api.search("tipo: business_request", undefined, 1); // i18n-ok: sintassi della ricerca, non un testo
    return r.items[0];
  } catch {
    return undefined;
  }
}

export async function loadExample(me: Me): Promise<VisitaExample> {
  const req = await findRequest(me);
  if (!req) return {};
  const devsecops = moduleOn(me, "devsecops");
  const ex: VisitaExample = { request: { key: req.key, title: req.title }, vulns: devsecops };
  const [pc, proj, prod, cert] = await Promise.all([
    percorsoApi.get(req.key).catch(() => null),
    moduleOn(me, "projects") ? projectsApi.ofRequest(req.key).catch(() => null) : null,
    devsecops ? rilasciApi.production(req.key).catch(() => null) : null,
    devsecops ? rilasciApi.certification(req.key).catch(() => null) : null,
  ]);
  ex.epic = pc?.delivery?.epics[0]?.key;
  ex.project = proj?.project?.key;
  // Per «commit e produzione» una story già in produzione, se c'è: mostra il codice e la data.
  const live =
    prod?.items.find((i) => i.type === "story" && i.production?.release_id) ??
    prod?.items.find((i) => i.production?.release_id);
  ex.story = live?.key ?? prod?.items[0]?.key;
  ex.release = live?.production?.release_id ?? undefined;
  ex.change = cert?.change.number;
  return ex;
}

/** Dove porta il passo con questo esempio; null se non c'è niente da mostrare. */
export function targetOf(step: VisitaStep, ex: VisitaExample): Target | null {
  const r = ex.request?.key;
  // Su una scheda diversa dalla prima si porta in vista la barra delle schede, con la scheda aperta.
  const el = (key: string | undefined, scheda?: string, anchor?: string): Target | null =>
    key
      ? {
          path: `/e/${encodeURIComponent(key)}`,
          ...(scheda ? { search: { scheda } } : {}),
          ...(anchor ? { anchor } : {}),
        }
      : null;
  switch (step) {
    case "richiesta":
      return el(r, "sintesi");
    case "valutazioni":
      return el(r, "valutazioni", "#tab-valutazioni");
    case "impatti":
      return el(r, "piano", "#tab-piano");
    case "approvazione":
      return el(r, "approvazioni", "#tab-approvazioni");
    case "progetto":
      return ex.project ? el(ex.project, "wp", "#tab-wp") : null;
    case "lavoro":
      return el(ex.epic);
    case "codice":
      return el(ex.story, undefined, '[data-testid="sezione-codice"]');
    case "rilascio":
      return ex.release ? { path: `/rilasci/${encodeURIComponent(ex.release)}` } : null;
    case "vulnerabilita":
      return ex.vulns ? { path: "/devsecops/vulnerabilita" } : null;
    case "certificazione":
      return ex.change ? { path: `/change/${encodeURIComponent(ex.change)}/certificazione` } : null;
    case "fine":
      return null;
  }
}

const STEP_KEYS: Record<VisitaStep, { title: Key; body: Key; who: Key }> = {
  richiesta: {
    title: "visita.step.richiesta.title",
    body: "visita.step.richiesta.body",
    who: "visita.step.richiesta.who",
  },
  valutazioni: {
    title: "visita.step.valutazioni.title",
    body: "visita.step.valutazioni.body",
    who: "visita.step.valutazioni.who",
  },
  impatti: { title: "visita.step.impatti.title", body: "visita.step.impatti.body", who: "visita.step.impatti.who" },
  approvazione: {
    title: "visita.step.approvazione.title",
    body: "visita.step.approvazione.body",
    who: "visita.step.approvazione.who",
  },
  progetto: { title: "visita.step.progetto.title", body: "visita.step.progetto.body", who: "visita.step.progetto.who" },
  lavoro: { title: "visita.step.lavoro.title", body: "visita.step.lavoro.body", who: "visita.step.lavoro.who" },
  codice: { title: "visita.step.codice.title", body: "visita.step.codice.body", who: "visita.step.codice.who" },
  rilascio: { title: "visita.step.rilascio.title", body: "visita.step.rilascio.body", who: "visita.step.rilascio.who" },
  vulnerabilita: {
    title: "visita.step.vulnerabilita.title",
    body: "visita.step.vulnerabilita.body",
    who: "visita.step.vulnerabilita.who",
  },
  certificazione: {
    title: "visita.step.certificazione.title",
    body: "visita.step.certificazione.body",
    who: "visita.step.certificazione.who",
  },
  fine: { title: "visita.step.fine.title", body: "visita.step.fine.body", who: "visita.step.fine.who" },
};

/**
 * Porta in vista la parte del passo appena la pagina l'ha disegnata (i dati arrivano dopo la
 * navigazione) e la segna con un bordo. Restituisce la funzione che toglie il segno.
 */
function showAnchor(selector: string): () => void {
  let el: HTMLElement | null = null;
  let tries = 0;
  const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const timer = window.setInterval(() => {
    el = document.querySelector<HTMLElement>(selector);
    if (!el && ++tries < 40) return;
    window.clearInterval(timer);
    if (!el) return;
    el.style.scrollMarginTop = "72px";
    el.scrollIntoView({ block: "start", behavior: reduce ? "auto" : "smooth" });
    el.style.outline = "3px solid var(--m-demand)";
    el.style.outlineOffset = "4px";
  }, 100);
  return () => {
    window.clearInterval(timer);
    if (el) {
      el.style.outline = "";
      el.style.outlineOffset = "";
    }
  };
}

const sameSearch = (a: Record<string, unknown>, b: Record<string, string> | undefined) =>
  b ? Object.entries(b).every(([k, v]) => a[k] === v) : true;

export function GuidedTour({ me, step: rawStep }: { me: Me; step: number }) {
  const t = useT();
  const navigate = useNavigate();
  const location = useRouterState({ select: (s) => s.location });
  const total = VISITA_STEPS.length;
  const index = Math.min(rawStep, total - 1);
  const step = VISITA_STEPS[index];
  const example = useQuery({
    queryKey: ["visita", "esempio", me.active_tenant?.tenant_id],
    queryFn: () => loadExample(me),
    staleTime: 5 * 60_000,
  });
  const ex = example.data;
  const target = ex ? targetOf(step, ex) : null;
  const titleRef = useRef<HTMLHeadingElement>(null);
  const boxRef = useRef<HTMLElement>(null);
  const titleId = useId();
  const bodyId = useId();
  const keys = STEP_KEYS[step];

  // Si va alla pagina del passo (una volta caricato l'esempio), poi il fuoco torna sul fumetto.
  const targetKey = target ? `${target.path}?${new URLSearchParams(target.search).toString()}` : "";
  useEffect(() => {
    if (!ex) return;
    const here =
      location.pathname === target?.path && sameSearch(location.search as Record<string, unknown>, target?.search);
    let live = true;
    let focus = 0;
    // Il fuoco va sul titolo a navigazione finita: prima la pagina che cambia lo perderebbe.
    const arrived =
      target && !here
        ? navigate({ to: target.path as never, search: (target.search ?? {}) as never })
        : Promise.resolve();
    void arrived.finally(() => {
      // Se il fuoco è già nel fumetto (frecce, «Avanti») resta dov'è: il titolo nuovo lo annuncia aria-live.
      if (live && !boxRef.current?.contains(document.activeElement))
        focus = window.setTimeout(() => titleRef.current?.focus({ preventScroll: true }), 60);
    });
    const stopAnchor = target?.anchor ? showAnchor(target.anchor) : undefined;
    return () => {
      live = false;
      window.clearTimeout(focus);
      stopAnchor?.();
    };
    // Solo al cambio di passo o di esempio: la navigazione dell'utente durante il passo non si annulla.
  }, [index, !!ex, targetKey]);

  const last = index === total - 1;
  const next = () => (last ? stopVisita() : goVisita(index + 1));
  const back = () => index > 0 && goVisita(index - 1);

  const note: string | null = example.isPending
    ? t("visita.loading")
    : !ex?.request
      ? t("visita.noExample")
      : step === "progetto" && !ex.project
        ? t("visita.step.progetto.notYet")
        : !target && step !== "fine"
          ? t("visita.noData")
          : null;

  return (
    <section
      ref={boxRef}
      role="dialog"
      aria-modal="false"
      aria-labelledby={titleId}
      aria-describedby={bodyId}
      data-testid="visita-guidata"
      data-step={step}
      onKeyDown={(e) => {
        const tag = (e.target as HTMLElement).tagName;
        if (e.key === "Escape") {
          e.preventDefault();
          stopVisita();
        } else if (tag !== "INPUT" && tag !== "TEXTAREA" && !e.altKey && !e.metaKey && !e.ctrlKey) {
          if (e.key === "ArrowRight") {
            e.preventDefault();
            next();
          } else if (e.key === "ArrowLeft") {
            e.preventDefault();
            back();
          }
        }
      }}
      className="fixed inset-x-2 bottom-[max(0.5rem,env(safe-area-inset-bottom))] z-[70] flex max-h-[48dvh] flex-col border-2 border-fg bg-bg text-fg shadow-[5px_5px_0_var(--m-demand)] md:inset-x-auto md:right-6 md:bottom-6 md:max-h-[70dvh] md:w-[25rem]"
    >
      <div className="flex items-baseline justify-between gap-3 border-b border-hair px-4 pt-3 pb-2">
        <p className="label m-0">{t("visita.title")}</p>
        <p className="m-0 font-mono text-[11.5px] text-muted tabular">{t("visita.counter", { n: index + 1, total })}</p>
      </div>
      <div className="flex min-h-0 flex-col gap-2 overflow-y-auto px-4 py-3">
        {index === 0 && ex?.request && (
          <p className="m-0 text-[12.5px] text-muted">
            {t("visita.example", { key: ex.request.key, title: ex.request.title })}
          </p>
        )}
        <h2
          ref={titleRef}
          id={titleId}
          tabIndex={-1}
          aria-live="polite"
          className="m-0 text-[17px] leading-snug font-bold outline-none focus-visible:underline"
        >
          {t(keys.title)}
        </h2>
        <p id={bodyId} className="m-0 leading-snug">
          {t(keys.body)}
        </p>
        {/* Dove stanno le valutazioni dipende dal modello scelto (docs/sviluppo/valutazioni-progetto.md). */}
        {(step === "valutazioni" || step === "progetto") && (
          <p className="m-0 text-[13px] leading-snug" data-testid="visita-dove-valutazioni">
            {t(step === "valutazioni" ? "visita.step.valutazioni.dove" : "visita.step.progetto.valutazioni")}
          </p>
        )}
        <p className="m-0 text-[13px] leading-snug">
          <span className="font-semibold">{t("visita.who")}</span> {t(keys.who)}
        </p>
        {note && (
          <p className="m-0 border-l-2 border-rule pl-2 text-[12.5px] text-muted" role="status">
            {note}
          </p>
        )}
        {step === "fine" && (
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            <li>
              <Link
                to="/da-fare"
                className="touch-44 inline-flex items-center text-accent underline"
                onClick={() => stopVisita()}
              >
                {t("visita.step.fine.todo")}
              </Link>
            </li>
            <li>
              <a
                href={DOCS_COME_FUNZIONA}
                target="_blank"
                rel="noreferrer noopener"
                className="touch-44 inline-flex items-center text-accent underline"
              >
                {t("visita.docs")}
                <span className="sr-only"> {t("visita.newTab")}</span>
              </a>
            </li>
          </ul>
        )}
      </div>
      <div className="flex items-center gap-2 border-t border-hair px-4 py-2.5">
        <div className="h-1 flex-1 bg-hair" aria-hidden="true">
          <div className="h-1 bg-fg" style={{ width: `${((index + 1) / total) * 100}%` }} />
        </div>
        <button type="button" className="btn touch-44" onClick={back} disabled={index === 0}>
          {t("visita.back")}
        </button>
        <button type="button" className="btn btn-primary touch-44" onClick={next}>
          {last ? t("visita.finish") : t("visita.next")}
        </button>
        <button
          type="button"
          className="touch-44 px-1 text-[12.5px] text-muted underline hover:text-fg"
          onClick={() => stopVisita()}
        >
          {t("visita.exit")}
        </button>
      </div>
    </section>
  );
}
