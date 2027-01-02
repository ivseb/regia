// Il pannello di un elemento: come va avanti, che dati chiede e che cosa succede negli altri elementi.
// Le schede cambiano lo stesso stato, che entra in vigore tutto insieme dalla barra in fondo.
import { Fragment, useMemo, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { Select } from "../../components/select";
import { useDraft } from "../../configHub/Draft";
import { Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { elementPanelRoute } from "../../router";
import { PageHeader, useMe } from "../../shell";
import { keyFrom } from "../processEditor/model";
import { metaNames, useRuleRefs } from "../processEditor/RuleSentence";
import { baseFields, withArticle, type Panel, type Tab } from "./context";
import { DataTab } from "./DataTab";
import { CHAIN, mainProcess, PanelError, useElements, type ElementEntry } from "./ElementsHome";
import { linksOf, LinksTab, opened } from "./LinksTab";
import { mainPath, same } from "./model";
import { PathTab } from "./PathTab";
import { ReviewsTab } from "./ReviewsTab";
import { openedTypes } from "./reviews";
import { SaveBar, type Outcome } from "./SaveBar";
import { draftKey, useElement, usePhases, type ElementData } from "./useElement";

export function ElementPanel() {
  const t = useT();
  const { type } = elementPanelRoute.useParams();
  const { process } = elementPanelRoute.useSearch();
  const { items, loading, error } = useElements();
  const item = items.find((x) => x.type.key === type);
  if (loading || error || !item)
    return (
      <>
        <PageHeader path={t("elementPanel.home.path")} title={t("elementPanel.home.title")} />
        <div className="px-4 md:px-7">
          {loading && <Loading />}
          <PanelError error={error} />
          {!loading && !error && (
            <>
              <p>{t("elementPanel.notHere")}</p>
              <Link to="/settings/elements" className="font-semibold text-accent">
                {t("elementPanel.all")}
              </Link>
            </>
          )}
        </div>
      </>
    );
  const chosen = item.processes.find((p) => p.key === process) ?? mainProcess(item);
  return <Reading key={chosen.key} item={item} items={items} processKey={chosen.key} />;
}

type Shown = { item: ElementEntry; items: ElementEntry[]; processKey: string };

/** Il pannello parte solo a dati letti: la bozza lasciata a metà si riprende dallo stato vero, non da uno vuoto. */
function Reading(props: Shown) {
  const t = useT();
  const { data, error } = useElement(props.item.type.key, props.processKey);
  if (data) return <Loaded {...props} data={data} />;
  return (
    <>
      <PageHeader
        path={t("elementPanel.home.path")}
        title={t("elementPanel.title", { name: withArticle(props.item.type.key, props.item.type.name) })}
      />
      <div className="px-4 md:px-7">{error ? <PanelError error={error} /> : <Loading />}</div>
    </>
  );
}

function Loaded({ item, items, processKey, data }: Shown & { data: ElementData }) {
  const t = useT();
  const navigate = useNavigate();
  const { tab = "path", phase: wanted, from: origin, review = "" } = elementPanelRoute.useSearch();
  const typeKey = item.type.key;
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const may = (...ks: string[]) =>
    perms.includes("*") || perms.includes("tenant.admin") || ks.some((k) => perms.includes(k));
  const { process, meta, base, start } = data;
  const locks = data.locks.items;
  const key = useMemo(() => draftKey(processKey, start), [processKey, start]);
  const draft = useDraft(start, key);
  const refs = useRuleRefs();
  const phasesOf = usePhases(
    Object.fromEntries(items.filter((x) => CHAIN.includes(x.type.key)).map((x) => [x.type.key, mainProcess(x).key])),
  );
  const [openField, setOpenField] = useState("");
  const [outcome, setOutcome] = useState<Outcome>("");
  const s = draft.draft;
  const names = useMemo(() => ({ ...metaNames(meta), reviewTypes: refs.reviewTypes }), [meta, refs.reviewTypes]);
  const search = (next: { tab?: Tab; phase?: string; from?: string; review?: string }) =>
    navigate({
      to: "/settings/elements/$type",
      params: { type: typeKey },
      search: (o: Record<string, unknown>) => ({ ...o, ...next, ...(next.tab === "path" ? { tab: undefined } : {}) }),
      replace: true,
      resetScroll: false,
    } as never);
  const typeName = (k: string) => items.find((x) => x.type.key === k)?.type.name ?? k;
  const title = withArticle(typeKey, item.type.name);

  const phase =
    s.def.phases.find((x) => wanted && same(x.name, wanted))?.name ??
    mainPath(s.def)[0]?.name ??
    s.def.phases[0]?.name ??
    "";
  const canPath = !!process.can_edit;
  const p: Panel = {
    typeKey,
    processKey,
    s,
    base,
    meta,
    names,
    refs,
    locks,
    responsible: data.locks.responsible,
    the: (k) => withArticle(k, typeName(k)),
    typeName,
    edit: (fn) => {
      setOutcome("");
      // Si applica subito, non al prossimo disegno: chi aggiunge una fase deve sapere che nome ha avuto.
      const n = structuredClone(s);
      fn(n);
      draft.setDraft(n);
    },
    questionnaires: data.questionnaires,
    canPath,
    canFields: canPath && may("fields.admin"),
    canLocks: canPath && data.locks.can_edit,
    canLinks: canPath && may("process.admin"),
    phase,
    from: s.def.phases.find((x) => origin && same(x.name, origin))?.name ?? "",
    // Da una valutazione si va alla freccia che la aspetta: cambia anche la scheda.
    pick: (name, from) => void search({ tab: "path", phase: name, from }),
    review,
    pickReview: (k) => void search({ review: k || undefined }),
    goTab: (k, field) => {
      setOpenField(field ?? "");
      void search({ tab: k });
    },
    goType: (k, ph) =>
      void navigate({
        to: "/settings/elements/$type",
        params: { type: k },
        search: { phase: ph, from: undefined, tab: undefined },
      }),
  };
  const newField = (from: string) => {
    const key = keyFrom(
      `new ${Date.now().toString(36)}`,
      s.fields.map((f) => f.key),
    );
    p.edit((n) =>
      n.fields.unshift({
        key,
        name: "",
        type: "string",
        values: [],
        from,
        until: "",
        isNew: true,
        rules: { visible_when: "", section: "" },
      }),
    );
    p.goTab("data", `${key}:edit`);
  };
  const links = linksOf(p);
  const more = opened(p);
  const reviewed = openedTypes(s.def).filter((k) => s.reviews.some((x) => x.key === k));
  const tabs: { key: Tab; name: string; count: string }[] = [
    { key: "path", name: t("elementPanel.tab.path"), count: String(s.def.phases.length) },
    ...(reviewed.length || (canPath && s.reviews.length)
      ? [{ key: "reviews" as const, name: t("elementPanel.tab.reviews"), count: String(reviewed.length) }]
      : []),
    {
      key: "data",
      name: t("elementPanel.tab.data"),
      count: String(s.fields.length + baseFields(meta, locks, s.def).length),
    },
    ...(links.length || more.length
      ? [
          {
            key: "links" as const,
            name: t("elementPanel.tab.links"),
            count: String(links.filter((l) => l.enabled).length + more.length),
          },
        ]
      : []),
  ];
  const current = tabs.some((x) => x.key === tab) ? tab : "path";
  return (
    <>
      <PageHeader
        path={t("elementPanel.home.path")}
        title={t("elementPanel.title", { name: title })}
        actions={
          <Link to="/processes/$key" params={{ key: processKey }} className="btn">
            {t("elementPanel.advanced")}
          </Link>
        }
      />
      <div className="flex min-w-0 flex-col gap-4 px-4 pb-8 md:px-7">
        <Chain p={p} items={items} tab={current} />
        {item.processes.length > 1 && <Variants item={item} processKey={processKey} />}
        {!canPath && <p className="m-0 text-muted">{t("elementPanel.readOnly")}</p>}
        <div role="group" aria-label={t("elementPanel.views")} className="flex flex-wrap gap-x-7 border-b border-hair">
          {tabs.map((x) => (
            <button
              key={x.key}
              type="button"
              aria-pressed={current === x.key}
              onClick={() => p.goTab(x.key)}
              className={`min-h-11 border-0 border-b-[3px] bg-transparent py-2 text-[15px] font-semibold ${current === x.key ? "border-accent text-fg" : "border-transparent text-muted hover:text-fg"}`}
            >
              {x.name} <span className="font-normal text-muted">{x.count}</span>
            </button>
          ))}
        </div>
        {current === "path" && <PathTab p={p} onNewField={newField} />}
        {current === "reviews" && <ReviewsTab p={p} />}
        {current === "data" && <DataTab p={p} open={openField} setOpen={setOpenField} onNew={() => newField("")} />}
        {current === "links" && <LinksTab p={p} phasesOf={phasesOf} />}
      </div>
      <SaveBar p={p} proc={process} outcome={outcome} setOutcome={setOutcome} onReset={draft.discard} />
    </>
  );
}

/** Da dove si arriva e dove si va: gli elementi della strada principale, con quanti legami li uniscono. */
function Chain({ p, items, tab }: { p: Panel; items: ElementEntry[]; tab: Tab }) {
  const t = useT();
  const shown = CHAIN.filter((k) => items.some((x) => x.type.key === k));
  const between = (a: string, b: string) =>
    p.s.links.filter((l) => l.enabled && [a, b].includes(l.from) && [a, b].includes(l.to)).length;
  return (
    <nav aria-label={t("elementPanel.elements")} className="flex flex-wrap items-center gap-y-2">
      {CHAIN.includes(p.typeKey) &&
        shown.map((k, i) => {
          const n = i ? between(shown[i - 1], k) : 0;
          return (
            <Fragment key={k}>
              {i > 0 && (
                <span className="px-2.5 text-[13px] whitespace-nowrap text-muted">
                  {n ? `${t("elementPanel.count.links", { count: n })} →` : "→"}
                </span>
              )}
              <Link
                to="/settings/elements/$type"
                params={{ type: k }}
                search={{ tab: tab === "path" ? undefined : tab }}
                aria-current={k === p.typeKey ? "page" : undefined}
                className={`inline-flex min-h-11 items-center border-2 px-3.5 py-1.5 font-semibold text-fg no-underline ${k === p.typeKey ? "border-accent bg-sel" : "border-hair hover:border-accent"}`}
              >
                {p.typeName(k)}
              </Link>
            </Fragment>
          );
        })}
      <Link
        to="/settings/elements"
        className={`inline-flex min-h-11 items-center font-semibold text-accent ${CHAIN.includes(p.typeKey) ? "ml-4" : ""}`}
      >
        {t("elementPanel.all")}
      </Link>
    </nav>
  );
}

/** Un tipo può avere più processi, ognuno per i suoi casi: si sceglie quale guardare. */
function Variants({ item, processKey }: { item: ElementEntry; processKey: string }) {
  const t = useT();
  const navigate = useNavigate();
  return (
    <label className="flex max-w-[420px] flex-col gap-1">
      <span className="label">{t("elementPanel.variant")}</span>
      <Select
        className="field"
        value={processKey}
        onChange={(e) =>
          void navigate({
            to: "/settings/elements/$type",
            params: { type: item.type.key },
            search: { process: e.target.value },
          })
        }
      >
        {item.processes.map((x) => (
          <option key={x.key} value={x.key}>
            {x.name}
          </option>
        ))}
      </Select>
    </label>
  );
}
