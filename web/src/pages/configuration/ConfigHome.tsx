// Configurazione → indice: una casa unica per tutte le
// impostazioni, per obiettivo e con ricerca, comprese quelle che stanno nelle pagine operative.
import { Select } from "../../components/select";
import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useLocation } from "@tanstack/react-router";
import { PageHeader } from "../../shell";
import { useMe } from "../../shell";
import { useT } from "../../i18n/react";
import {
  GOALS,
  configEntries,
  goalDescription,
  goalTitle,
  ownEntries,
  searchEntries,
  workEntries,
} from "../../configHub/configIndex";
import { searchQuestions, whatToDo } from "../../configHub/questions";
import { LaunchTasks } from "../setup/LaunchTasks";
import { MyAreas } from "../../components/OwnersUi";
import { ContentResults, useContents } from "./ConfigContents";

/** Quante domande di «Cosa vuoi fare?» si vedono subito; le altre stanno dietro «Altre N domande». */
const DOMANDE_VISIBILI = 6;
/** Quanti gruppi per obiettivo partono aperti a schermo largo: gli altri si aprono con un clic. */
const GRUPPI_APERTI = 4;
const SCHERMO_STRETTO = "(max-width: 767px)";

/** Vero sotto i 768 px: i gruppi dell'indice partono chiusi, come intestazioni con il numero di voci. */
function useStretto(): boolean {
  const [stretto, setStretto] = useState(
    () => typeof window !== "undefined" && !!window.matchMedia?.(SCHERMO_STRETTO).matches,
  );
  useEffect(() => {
    const mq = window.matchMedia?.(SCHERMO_STRETTO);
    if (!mq) return;
    const on = () => setStretto(mq.matches);
    on();
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  }, []);
  return stretto;
}

export function ConfigHome() {
  const t = useT();
  const me = useMe();
  const perms = me.data?.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  const [q, setQ] = useState("");
  const search = useRef<HTMLInputElement>(null);
  const all = useMemo(() => configEntries(me.data), [me.data, t]);
  // Scadenze e budget sono elenchi di lavoro: chi li cerca li trova, chi sfoglia le impostazioni no.
  const work = useMemo(() => workEntries(me.data), [me.data, t]);
  const own = useMemo(() => ownEntries(all), [all]);
  const shown = useMemo(() => (q.trim() ? searchEntries([...all, ...work], q) : own), [all, own, work, q]);
  const domande = useMemo(() => whatToDo(me.data), [me.data, t]);
  const foundF = useMemo(() => searchQuestions(domande, q), [domande, q]);
  const inside = useContents(q);
  const stretto = useStretto();
  const [altre, setOthers] = useState(false);
  // Scelte della persona sui gruppi; dove non ha scelto, a schermo largo sono aperti e a schermo stretto chiusi.
  const [chosenOnes, setChosen] = useState<Record<string, boolean>>({});
  const hash = useLocation({ select: (l) => l.hash });
  const cerca = q.trim() !== "";
  const goals = cerca ? [...new Set(shown.map((e) => e.goal))] : GOALS.filter((g) => shown.some((e) => e.goal === g));
  function jumpTo(goal: string) {
    if (!goal) return;
    setChosen((state) => ({ ...state, [goal]: true }));
    window.requestAnimationFrame(() => {
      const heading = document.getElementById(`obiettivo-${goal}`);
      heading?.querySelector("button")?.focus({ preventScroll: true });
      heading?.scrollIntoView({ block: "start" });
    });
  }
  // Un collegamento con l'ancora di un gruppo (per esempio «Collegare un sistema») lo apre.
  useEffect(() => {
    const m = /^obiettivo-(.+)$/.exec(hash ?? "");
    if (!m) return;
    setChosen((c) => ({ ...c, [m[1]]: true }));
    window.setTimeout(() => document.getElementById(`obiettivo-${m[1]}`)?.scrollIntoView?.(), 0);
  }, [hash]);
  return (
    <>
      <PageHeader
        path={t("configHub.indice.path")}
        title={t("configHub.indice.title")}
        aiuto={t("configHub.indice.intro")}
      />
      <div className="flex flex-col gap-6 px-4 pb-12 md:px-7">
        <div className="ux-finder">
          <div className="grid items-end gap-3 md:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label">{t("configHub.indice.search")}</span>
              <input
                ref={search}
                type="search"
                className="field w-full"
                value={q}
                placeholder={t("configHub.indice.searchPlaceholder")}
                onChange={(e) => setQ(e.target.value)}
              />
            </label>
            {!cerca && goals.length > 1 && (
              <label className="flex min-w-0 flex-col gap-1">
                <span className="label">{t("ux.setupMenu")}</span>
                <Select
                  aria-label={t("ux.setupMenu")}
                  className="field w-full"
                  value=""
                  onChange={(e) => jumpTo(e.target.value)}
                >
                  <option value="">{t("ux.setupAll")}</option>
                  {goals.map((goal) => (
                    <option key={goal} value={goal}>
                      {goalTitle(goal)} ({shown.filter((e) => e.goal === goal).length})
                    </option>
                  ))}
                </Select>
              </label>
            )}
            {cerca && (
              <div className="flex min-h-11 flex-wrap items-center justify-between gap-x-3 text-[13px]">
                <span role="status">
                  {!inside.loading && t("ux.results", { n: shown.length + foundF.length + inside.hits.length })}
                </span>
                <button
                  type="button"
                  className="touch-44 font-semibold text-accent hover:underline"
                  onClick={() => {
                    setQ("");
                    search.current?.focus();
                  }}
                >
                  {t("ux.clearFind")}
                </button>
              </div>
            )}
          </div>
        </div>
        {!cerca && own.length === 0 && me.data && (
          <p className="m-0 max-w-[70ch]" data-testid="config-niente">
            {t("configHub.indice.nothingYours")}{" "}
            <Link to="/profile" className="font-semibold text-accent underline">
              {t("configHub.indice.toProfile")}
            </Link>
          </p>
        )}
        {!cerca && (
          <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-2">
            <div className="flex flex-col gap-6">
              <div className="grid grid-cols-1 gap-3 md:grid-cols-2" data-testid="config-ingressi">
                {admin && (
                  <Link
                    to="/settings/setup"
                    className="flex min-h-11 flex-col gap-1 border border-hair p-3 text-fg no-underline hover:border-rule hover:text-accent"
                    data-testid="ingresso-avvio"
                  >
                    <span className="text-[16px] font-bold">{t("path.start")}</span>
                    <span className="text-[12.5px] text-muted">{t("settings.homeSetup.ingresso")}</span>
                  </Link>
                )}
                {all.some((e) => e.id === "elements") && (
                  <Link
                    to="/settings/elements"
                    className="flex min-h-11 flex-col gap-1 border border-hair p-3 text-fg no-underline hover:border-rule hover:text-accent"
                    data-testid="ingresso-elementi"
                  >
                    <span className="text-[16px] font-bold">{t("elementPanel.home.title")}</span>
                    <span className="text-[12.5px] text-muted">{t("elementPanel.home.entry")}</span>
                  </Link>
                )}
                {own.length > 0 && (
                  <Link
                    to="/process-map"
                    className="flex min-h-11 flex-col gap-1 border border-hair p-3 text-fg no-underline hover:border-rule hover:text-accent"
                    data-testid="ingresso-mappa"
                  >
                    <span className="text-[16px] font-bold">{t("map.ingresso.title")}</span>
                    <span className="text-[12.5px] text-muted">{t("map.ingresso.text")}</span>
                  </Link>
                )}
              </div>
              {admin && (
                <nav aria-label={t("configHub.indice.goal.organization")} data-testid="config-accessi">
                  <h2 className="m-0 border-b-2 border-rule pb-1.5 text-[18px] font-bold">
                    {t("configHub.indice.goal.organization")}
                  </h2>
                  <div className="flex flex-wrap gap-x-4">
                    {all
                      .filter((e) => ["org", "people", "groups", "chiFaCosa", "roles"].includes(e.id))
                      .map((e) => (
                        <Link
                          key={e.id}
                          to={e.to}
                          search={e.search as never}
                          className="inline-flex min-h-11 items-center font-semibold text-accent underline"
                        >
                          {e.title}
                        </Link>
                      ))}
                  </div>
                </nav>
              )}
              {!admin && !!me.data?.active_tenant?.config?.length && <LaunchTasks />}
              <MyAreas />
            </div>
            {domande.length > 0 && (
              <section className="flex flex-col" aria-labelledby="cosa-fare" data-testid="cosa-fare">
                <div className="flex flex-wrap items-baseline gap-x-3 border-b-2 border-rule pb-1.5">
                  <h2 id="cosa-fare" className="m-0 scroll-mt-5 text-[18px] font-bold">
                    {t("configHub.whatToDo.title")}
                  </h2>
                  <span className="text-[12.5px] text-muted">{t("configHub.whatToDo.intro")}</span>
                </div>
                <ul id="cosa-fare-elenco" className="m-0 list-none p-0">
                  {(altre ? domande : domande.slice(0, DOMANDE_VISIBILI)).map((d) => (
                    <li key={d.id} className="border-b border-hair" data-testid={`domanda-${d.id}`}>
                      <Link
                        to={d.to}
                        search={d.search as never}
                        hash={d.hash}
                        className="flex min-h-11 flex-col gap-0.5 py-2.5 text-fg no-underline hover:text-accent"
                      >
                        <span className="font-semibold">{d.text}</span>
                        {d.hint && <span className="text-[12.5px] text-muted">{d.hint}</span>}
                      </Link>
                    </li>
                  ))}
                </ul>
                {domande.length > DOMANDE_VISIBILI && (
                  <button
                    type="button"
                    className="min-h-11 self-start py-2.5 text-left font-semibold text-accent underline"
                    aria-expanded={altre}
                    aria-controls="cosa-fare-elenco"
                    data-testid="cosa-fare-altre"
                    onClick={() => setOthers((v) => !v)}
                  >
                    {altre
                      ? t("configHub.whatToDo.less")
                      : t("configHub.whatToDo.altre", { count: domande.length - DOMANDE_VISIBILI })}
                  </button>
                )}
              </section>
            )}
          </div>
        )}
        {foundF.length > 0 && (
          <section
            className="flex max-w-3xl flex-col"
            aria-labelledby="cosa-fare-trovate"
            data-testid="cosa-fare-trovate"
          >
            <h2 id="cosa-fare-trovate" className="m-0 border-b-2 border-rule pb-1.5 text-[18px] font-bold">
              {t("configHub.whatToDo.title")}
            </h2>
            <ul className="m-0 list-none p-0">
              {foundF.map((d) => (
                <li key={d.id} className="border-b border-hair" data-testid={`domanda-trovata-${d.id}`}>
                  <Link
                    to={d.to}
                    search={d.search as never}
                    hash={d.hash}
                    className="flex min-h-11 flex-col gap-0.5 py-2.5 text-fg no-underline hover:text-accent"
                  >
                    <span className="font-semibold">{d.text}</span>
                    {d.hint && <span className="text-[12.5px] text-muted">{d.hint}</span>}
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        )}
        {shown.length === 0 && foundF.length === 0 && inside.hits.length === 0 && !inside.loading && (
          <p className="m-0 text-muted" role="status">
            {inside.active ? t("config.cerca.nessuno") : t("configHub.indice.none")}
          </p>
        )}
        <ContentResults hits={inside.hits} entries={all} />
        <div className="grid grid-cols-1 items-start gap-x-8 gap-y-4 lg:grid-cols-2">
          {goals.map((g, pos) => {
            const items = shown.filter((e) => e.goal === g);
            // Cercando si aprono da soli tutti i gruppi con risultati; altrimenti a schermo largo
            // restano aperti i primi GRUPPI_APERTI, gli altri sono intestazioni con il numero di voci.
            const aperto = cerca || (chosenOnes[g] ?? (!stretto && pos < GRUPPI_APERTI));
            return (
              <section
                key={g}
                className="flex flex-col"
                aria-labelledby={`obiettivo-${g}`}
                data-testid={`obiettivo-${g}`}
              >
                <h2 id={`obiettivo-${g}`} className="m-0 scroll-mt-5 text-[18px] font-bold">
                  <button
                    type="button"
                    className="flex min-h-11 w-full flex-wrap items-baseline gap-x-3 border-b-2 border-rule pb-1.5 text-left"
                    aria-expanded={aperto}
                    aria-controls={`obiettivo-${g}-voci`}
                    disabled={cerca}
                    onClick={() => setChosen((c) => ({ ...c, [g]: !aperto }))}
                  >
                    <span aria-hidden="true" className="font-mono text-[13px] text-muted">
                      {aperto ? "−" : "+"}
                    </span>
                    <span>{goalTitle(g)}</span>
                    <span className="text-[12.5px] font-normal text-muted">{goalDescription(g)}</span>
                    <span className="ml-auto font-mono text-[11.5px] font-normal text-muted tabular">
                      {t("configHub.indice.count", { count: items.length })}
                    </span>
                  </button>
                </h2>
                <ul id={`obiettivo-${g}-voci`} hidden={!aperto} className="m-0 grid list-none grid-cols-1 p-0">
                  {items.map((e) => (
                    <li key={e.id} className="border-b border-hair">
                      <Link
                        to={e.to}
                        search={e.search as never}
                        className="flex min-h-11 flex-col justify-center gap-0.5 py-1.5 text-fg no-underline hover:text-accent"
                        title={e.description}
                        aria-label={
                          e.readOnly
                            ? t("configHub.indice.openReadOnly", { name: e.title })
                            : t("configHub.indice.open", { name: e.title })
                        }
                      >
                        {/* Sola lettura: un'etichetta di testo accanto al titolo, e la voce resta nel suo
                          obiettivo. Raccoglierle in fondo («Puoi solo consultare») le toglierebbe dal
                          posto in cui la persona le cerca, e chi legge soltanto (auditor, PMO) le
                          troverebbe quasi tutte in quel gruppo, che diventerebbe un secondo indice. */}
                        <span className="flex flex-wrap items-baseline gap-x-2">
                          <span className="font-semibold">{e.title}</span>
                          {e.readOnly && (
                            <span
                              className="border border-rule px-1.5 text-[11.5px] font-semibold text-muted"
                              data-testid={`sola-lettura-${e.id}`}
                            >
                              {t("configHub.indice.readOnly")}
                            </span>
                          )}
                        </span>
                        <span className="truncate text-[12.5px] text-muted">{e.description}</span>
                      </Link>
                    </li>
                  ))}
                </ul>
              </section>
            );
          })}
        </div>
      </div>
    </>
  );
}
