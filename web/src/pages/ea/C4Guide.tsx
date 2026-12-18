// Guida del diagramma C4: il riquadro «Da dove vengono i riquadri» (cosa ha trovato il calcolo
// nel catalogo e cosa manca) e le aggiunte fatte dal diagramma stesso (un sistema collegato,
// un database o una tecnologia). Quello che si aggiunge entra nel catalogo: il diagramma si
// ricalcola sul server a ogni apertura, qui basta chiedere il modello aggiornato.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../select";
import { ErrorNote, SectionTitle, useInvioUnico } from "../../ui";
import { eaApi, type C4Model, type GraphNode, type RelationType } from "../../eaApi";
import { useT } from "../../i18n/react";

type Row = {
  id: string;
  label: string;
  count: number;
  zero: string;
  counts: boolean;
  action?: "link" | "tech";
  to?: "deps" | "services" | "tech" | "element";
};

/** Le righe pertinenti al livello del diagramma. */
function rowsOf(m: C4Model, t: ReturnType<typeof useT>): Row[] {
  const s = m.sources;
  const deps: Row = {
    id: "deps",
    label: t(m.level === "component" ? "altro.c4g.src.depsComp" : "altro.c4g.src.deps", { count: s.dependencies }),
    count: s.dependencies,
    zero: t(m.level === "component" ? "altro.c4g.src.zeroDepsComp" : "altro.c4g.src.zeroDeps"),
    counts: true,
    action: "link",
    to: "deps",
  };
  const databases: Row = {
    id: "databases",
    label: t("altro.c4g.src.databases", { count: s.databases }),
    count: s.databases,
    zero: t("altro.c4g.src.zeroDatabases"),
    counts: true,
    action: m.level === "container" ? "tech" : undefined,
    to: m.level === "container" ? undefined : "element",
  };
  if (m.level === "context") return [deps];
  if (m.level === "container") {
    return [
      deps,
      {
        id: "services",
        label: t("altro.c4g.src.services", { count: s.services }),
        count: s.services,
        zero: t("altro.c4g.src.zeroServices"),
        counts: true,
        to: "services",
      },
      databases,
      {
        id: "tech",
        label: t("altro.c4g.src.tech", { count: s.technologies }),
        count: s.technologies,
        zero: t("altro.c4g.src.zeroTech"),
        counts: false,
        action: "tech",
      },
      {
        id: "assets",
        label: t("altro.c4g.src.assets", { count: s.assets }),
        count: s.assets,
        zero: t("altro.c4g.src.zeroAssets"),
        counts: true,
        to: "element",
      },
    ];
  }
  return [
    {
      id: "modules",
      label: t("altro.c4g.src.modules", { count: s.modules }),
      count: s.modules,
      zero: t("altro.c4g.src.zeroModules"),
      counts: true,
      to: "element",
    },
    deps,
    databases,
  ];
}

/** Il nodo del catalogo da cui parte il diagramma (serve per il link alla scheda e per i moduli). */
function useRoot(m: C4Model): GraphNode | undefined {
  const graph = useQuery({ queryKey: ["ea", "graph"], queryFn: eaApi.graph, staleTime: 30_000 });
  return graph.data?.nodes.find((n) => n.id === m.root_id);
}

export function C4Fonti({
  model,
  canWrite,
  onOpen,
}: {
  model: C4Model;
  canWrite: boolean;
  onOpen: (what: "link" | "tech") => void;
}) {
  const t = useT();
  const root = useRoot(model);
  const rows = rowsOf(model, t);
  const counted = rows.filter((r) => r.counts);
  const empty = counted.filter((r) => r.count === 0).length;
  const poor = empty === counted.length;
  const goto = (r: Row) => {
    if (r.to === "deps")
      return (
        <Link to="/architettura/dipendenze" className="text-accent underline">
          {t("altro.c4g.src.goDeps")}
        </Link>
      );
    if (r.to === "services")
      return (
        <Link to="/devsecops/ambienti" className="text-accent underline">
          {t("altro.c4g.src.goServices")}
        </Link>
      );
    if (r.to === "element" && root)
      return (
        <Link to="/e/$key" params={{ key: root.key }} className="text-accent underline">
          {t("altro.c4g.src.goElement")}
        </Link>
      );
    return null;
  };
  return (
    <details
      open={poor}
      className={`mx-4 mb-2 border md:mx-7 ${poor ? "border-flag" : "border-hair"}`}
      data-testid="c4-fonti"
    >
      <summary className="flex cursor-pointer flex-wrap items-baseline gap-x-3 px-3 py-2">
        <span className={`label ${poor ? "text-flag" : ""}`}>{t("altro.c4g.src.title")}</span>
        <span className="text-[12.5px] text-muted">
          {empty === 0
            ? t("altro.c4g.src.summaryOk")
            : t("altro.c4g.src.summary", { count: empty, total: counted.length })}
        </span>
      </summary>
      <div className="flex flex-col gap-2 border-t border-hair px-3 py-2">
        <p className="m-0 text-[12.5px] text-muted">{t("altro.c4g.src.intro")}</p>
        {poor && (
          <p role="status" className="m-0 text-[13px] font-semibold text-flag">
            {t("altro.c4g.src.poor")}
          </p>
        )}
        <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
          {rows.map((r) => (
            <li
              key={r.id}
              className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 text-[13px]"
              data-fonte={r.id}
              data-count={r.count}
            >
              <span className="min-w-0 flex-[1_1_220px]">
                <span className={r.count === 0 && r.counts ? "font-semibold" : ""}>{r.label}</span>
                {r.count === 0 && <span className="block text-[12.5px] text-muted">{r.zero}</span>}
              </span>
              {r.count === 0 && (
                <span className="flex flex-wrap gap-x-3 text-[12.5px]">
                  {canWrite && r.action && (
                    <button className="text-accent underline" onClick={() => onOpen(r.action!)}>
                      {r.action === "link" ? t("altro.c4g.add.openLink") : t("altro.c4g.add.openTech")}
                    </button>
                  )}
                  {goto(r)}
                </span>
              )}
            </li>
          ))}
        </ul>
      </div>
    </details>
  );
}

const fits = (keys: string[] | null | undefined, type: string) => !keys || keys.length === 0 || keys.includes(type);
const label = (n: GraphNode) => `${n.name} · ${n.key}${n.code ? ` · ${n.code}` : ""} · ${n.type_name}`;

/** Pannello di destra: i due moduli per aggiungere al catalogo. `open` dice quale è aperto. */
export function C4Aggiungi({
  model,
  open,
  onOpen,
  onChanged,
}: {
  model: C4Model;
  open: "link" | "tech" | null;
  onOpen: (w: "link" | "tech" | null) => void;
  onChanged: () => Promise<void>;
}) {
  const t = useT();
  return (
    <section
      className="flex flex-col gap-2 border-t border-hair pt-3"
      aria-label={t("altro.c4g.add.title")}
      id="c4-aggiungi"
    >
      <span className="label">{t("altro.c4g.add.title")}</span>
      <p className="m-0 text-[12.5px] text-muted">{t("altro.c4g.add.help")}</p>
      {open !== "link" && (
        <button className="btn self-start" onClick={() => onOpen("link")}>
          {t("altro.c4g.add.openLink")}
        </button>
      )}
      {open === "link" && <AddLink model={model} onClose={() => onOpen(null)} onChanged={onChanged} />}
      {model.level === "container" && open !== "tech" && (
        <button className="btn self-start" onClick={() => onOpen("tech")}>
          {t("altro.c4g.add.openTech")}
        </button>
      )}
      {model.level === "container" && open === "tech" && (
        <AddTech model={model} onClose={() => onOpen(null)} onChanged={onChanged} />
      )}
    </section>
  );
}

function AddLink({
  model,
  onClose,
  onChanged,
}: {
  model: C4Model;
  onClose: () => void;
  onChanged: () => Promise<void>;
}) {
  const t = useT();
  const qc = useQueryClient();
  const graph = useQuery({ queryKey: ["ea", "graph"], queryFn: eaApi.graph, staleTime: 30_000 });
  const types = useQuery({ queryKey: ["ea", "relation-types"], queryFn: eaApi.relationTypes });
  const nodes = graph.data?.nodes ?? [];
  // Il sistema di partenza: la radice, oppure (componenti) uno dei moduli dell'asset.
  const modules = model.nodes.filter((n) => n.kind === "component" && n.element_id);
  const [subjectId, setSubjectId] = useState("");
  const subjectKey = model.level === "component" ? subjectId || modules[0]?.element_id || "" : model.root_id;
  const subject = nodes.find((n) => n.id === subjectKey);
  const [otherId, setOtherId] = useState("");
  const [dir, setDir] = useState<"out" | "in">("out");
  const [typeKey, setTypeKey] = useState("");
  const [protocol, setProtocol] = useState("");
  const [data, setData] = useState("");
  const [done, setDone] = useState(false);
  const other = nodes.find((n) => n.id === otherId);

  const all = (types.data?.items ?? []).filter((x) => !x.archived && x.category === "dependency");
  const typeOpts: RelationType[] = !subject
    ? []
    : all.filter((x) => {
        const [a, b] = dir === "out" ? [subject, other] : [other, subject];
        if (!b || !a) return fits(x.source_types, subject.type) || fits(x.target_types, subject.type);
        return fits(x.source_types, a.type) && fits(x.target_types, b.type);
      });
  const rt = typeOpts.find((x) => x.key === typeKey) ?? typeOpts[0];
  const has = (k: string) => !!rt?.attrs_schema?.fields.some((f) => f.key === k);
  const candidates = nodes
    .filter(
      (n) =>
        n.state_category !== "done" && n.id !== subjectKey && (n.type === "application" || n.type === "logical_asset"),
    )
    .sort((a, b) => a.name.localeCompare(b.name));

  const create = useInvioUnico({
    mutationFn: async () => {
      const attrs: Record<string, unknown> = {};
      if (protocol.trim() && has("protocol")) attrs.protocol = protocol.trim();
      if (data.trim() && has("data")) attrs.data = data.trim();
      const [src, tgt] = dir === "out" ? [subjectKey, otherId] : [otherId, subjectKey];
      await eaApi.createRelation(rt!.key, src, tgt, attrs);
      qc.invalidateQueries({ queryKey: ["ea"] });
      await onChanged();
    },
    onSuccess: () => {
      setOtherId("");
      setProtocol("");
      setData("");
      setDone(true);
    },
  });
  return (
    <form
      className="flex flex-col gap-2 border border-hair p-2"
      aria-label={t("altro.c4g.link.title")}
      onSubmit={(e) => {
        e.preventDefault();
        setDone(false);
        if (rt && otherId && subjectKey) create.mutate();
      }}
    >
      <SectionTitle>{t("altro.c4g.link.title")}</SectionTitle>
      {!subject && !graph.isPending && <p className="m-0 text-[12.5px] text-danger">{t("altro.c4g.link.noRoot")}</p>}
      {model.level === "component" && modules.length > 0 && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("altro.c4g.link.subject")}</span>
          <Select className="field" value={subjectKey} onChange={(e) => (setSubjectId(e.target.value), setOtherId(""))}>
            {modules.map((n) => (
              <option key={n.id} value={n.element_id!}>
                {n.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("altro.c4g.link.other")}</span>
        <Select
          className="field"
          aria-label={t("altro.c4g.link.other")}
          value={otherId}
          onChange={(e) => (setOtherId(e.target.value), setDone(false))}
        >
          <option value="">{t("altro.c4g.link.choose")}</option>
          {candidates.map((n) => (
            <option key={n.id} value={n.id}>
              {label(n)}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("altro.c4g.link.dir")}</span>
        <Select className="field" value={dir} onChange={(e) => setDir(e.target.value as "out" | "in")}>
          <option value="out">{t("altro.c4g.link.dirOut")}</option>
          <option value="in">{t("altro.c4g.link.dirIn")}</option>
        </Select>
      </label>
      {typeOpts.length === 0 && subject ? (
        <p className="m-0 text-[12.5px] text-muted">{t("altro.c4g.link.noTypes")}</p>
      ) : (
        <label className="flex flex-col gap-1">
          <span className="label">{t("altro.c4g.link.type")}</span>
          <Select className="field" value={rt?.key ?? ""} onChange={(e) => setTypeKey(e.target.value)}>
            {typeOpts.map((x) => (
              <option key={x.key} value={x.key}>
                {x.outward_name}
              </option>
            ))}
          </Select>
        </label>
      )}
      {has("protocol") && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("altro.c4g.link.protocol")}</span>
          <input className="field" value={protocol} onChange={(e) => setProtocol(e.target.value)} maxLength={60} />
        </label>
      )}
      {has("data") && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("altro.c4g.link.data")}</span>
          <input className="field" value={data} onChange={(e) => setData(e.target.value)} maxLength={120} />
        </label>
      )}
      {rt && subject && other && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("altro.c4g.link.preview", {
            a: dir === "out" ? subject.name : other.name,
            rel: rt.outward_name,
            b: dir === "out" ? other.name : subject.name,
          })}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={create.isPending || !rt || !otherId || !subject}>
          {t("altro.c4g.link.submit")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("altro.c4g.add.close")}
        </button>
      </div>
      {done && (
        <p role="status" className="m-0 text-[12.5px]">
          {t("altro.c4g.link.done")}
        </p>
      )}
      <ErrorNote error={create.error} />
    </form>
  );
}

function AddTech({
  model,
  onClose,
  onChanged,
}: {
  model: C4Model;
  onClose: () => void;
  onChanged: () => Promise<void>;
}) {
  const t = useT();
  const qc = useQueryClient();
  const root = useRoot(model);
  const techs = useQuery({ queryKey: ["ea", "technologies"], queryFn: eaApi.technologies });
  const [pick, setPick] = useState("");
  const [done, setDone] = useState(false);
  const profile = useQuery({
    queryKey: ["ea", "profile", root?.key],
    queryFn: () => eaApi.profile(root!.key),
    enabled: !!root,
  });
  const have = new Set((profile.data?.technologies ?? []).map((x) => x.id));
  const free = (techs.data?.items ?? []).filter((x) => !have.has(x.id));
  const add = useInvioUnico({
    mutationFn: async () => {
      // L'API sostituisce l'insieme delle tecnologie: si rilegge quello attuale per non perdere nulla.
      const cur = await eaApi.profile(root!.key);
      const ids = [...new Set([...cur.technologies.map((x) => x.id), pick])];
      await eaApi.setTechnologies(root!.key, ids);
      qc.invalidateQueries({ queryKey: ["ea"] });
      await onChanged();
    },
    onSuccess: () => {
      setPick("");
      setDone(true);
    },
  });
  const loaded = techs.isSuccess && (!root || profile.isSuccess);
  return (
    <form
      className="flex flex-col gap-2 border border-hair p-2"
      aria-label={t("altro.c4g.tech.title")}
      onSubmit={(e) => {
        e.preventDefault();
        setDone(false);
        if (pick && root) add.mutate();
      }}
    >
      <SectionTitle>{t("altro.c4g.tech.title")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("altro.c4g.tech.help")}</p>
      {loaded && (techs.data?.items.length ?? 0) === 0 ? (
        <p className="m-0 text-[12.5px]">{t("altro.c4g.tech.empty")}</p>
      ) : loaded && free.length === 0 ? (
        <p className="m-0 text-[12.5px]">{t("altro.c4g.tech.allUsed")}</p>
      ) : (
        <label className="flex flex-col gap-1">
          <span className="label">{t("altro.c4g.tech.pick")}</span>
          <Select className="field" value={pick} onChange={(e) => (setPick(e.target.value), setDone(false))}>
            <option value="">{t("altro.c4g.tech.choose")}</option>
            {free.map((x) => (
              <option key={x.id} value={x.id}>
                {`${x.name}${x.version ? ` ${x.version}` : ""}${x.category ? ` · ${x.category}` : ""}`}
              </option>
            ))}
          </Select>
        </label>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {free.length > 0 && (
          <button className="btn btn-primary" disabled={add.isPending || !pick || !root}>
            {t("altro.c4g.tech.submit")}
          </button>
        )}
        <Link to="/architettura/razionalizzazione" className="text-[12.5px] text-accent underline">
          {t("altro.c4g.tech.goCatalog")}
        </Link>
        <button type="button" className="btn" onClick={onClose}>
          {t("altro.c4g.add.close")}
        </button>
      </div>
      {done && (
        <p role="status" className="m-0 text-[12.5px]">
          {t("altro.c4g.tech.done")}
        </p>
      )}
      <ErrorNote error={add.error} />
    </form>
  );
}
