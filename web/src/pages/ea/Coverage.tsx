import { usePages } from "../../components/Pages";
import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { eaApi, type Capability } from "../../api/eaApi";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";

export function Quality() {
  const t = useT(),
    [open, setOpen] = useState(false),
    [filter, setFilter] = useState("all"),
    [search, setSearch] = useState("");
  const graph = useQuery({ queryKey: ["ea", "graph"], queryFn: eaApi.graph, enabled: open, staleTime: 60000 });
  const caps = useQuery({
    queryKey: ["ea", "capabilities"],
    queryFn: eaApi.capabilities,
    enabled: open,
    staleTime: 60000,
  });
  const rows = useMemo(() => {
    const g = graph.data;
    if (!g || !caps.data) return [];
    const covered = new Set(caps.data.items.flatMap((c) => c.applications.map((a) => a.id)));
    const kinds = new Set(g.edge_types.filter((e) => e.category === "dependency").map((e) => e.key));
    const links = new Set(g.edges.filter((e) => kinds.has(e.type)).flatMap((e) => [e.source, e.target]));
    return g.nodes
      .filter((n) => n.type === "application" && n.state_category !== "done")
      .map((n) => ({ n, owner: !n.team, cap: !covered.has(n.id), dep: !links.has(n.id), strategy: !n.time }));
  }, [graph.data, caps.data]);
  const labels = {
    owner: t("ea.coverage.owner"),
    cap: t("ea.coverage.missingCap"),
    dep: t("ea.coverage.missingDep"),
    strategy: t("ea.coverage.missingTime"),
  };
  const checks = Object.keys(labels) as Array<keyof typeof labels>;
  const items = rows.filter(
    (r) =>
      checks.some((k) => (filter === "all" || filter === k) && r[k]) &&
      [r.n.name, r.n.code, r.n.team].join(" ").toLowerCase().includes(search.toLowerCase().trim()),
  );
  const slice = usePages(items, JSON.stringify([search, filter]), 25);
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2 text-[13px]">
        <Link to="/architecture/capability" className="btn no-underline">
          {t("ea.coverage.which")}
        </Link>
        <Link to="/architecture/map" className="btn no-underline">
          {t("ea.coverage.scope")}
        </Link>
        <Link to="/architecture/diagrams" className="btn no-underline">
          {t("ea.coverage.design")}
        </Link>
        <button className="btn" aria-expanded={open} onClick={() => setOpen(!open)}>
          {t("ea.coverage.quality")}
        </button>
      </div>
      {open && (
        <section className="flex flex-col gap-3 rounded border border-hair p-4 text-[13px]">
          <p className="m-0">{t("ea.coverage.qualityHelp")}</p>
          <ErrorNote error={graph.error ?? caps.error} />
          {graph.data && caps.data && (
            <>
              <div className="flex flex-wrap items-end gap-2">
                <Select
                  className="field max-w-full"
                  value={filter}
                  onChange={(e) => setFilter(e.target.value)}
                  aria-label={t("ea.coverage.quality")}
                >
                  <option value="all">{t("ea.coverage.allIssues")}</option>
                  {checks.map((k) => (
                    <option key={k} value={k}>
                      {labels[k]} · {rows.filter((r) => r[k]).length}
                    </option>
                  ))}
                </Select>
                <input
                  className="field min-w-0 flex-1"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder={t("ea.coverage.find")}
                  aria-label={t("ea.coverage.find")}
                />
                <b>
                  {items.length} / {rows.length}
                </b>
              </div>
              {slice.controls}
              <div className="max-h-80 divide-y divide-hair overflow-auto">
                {slice.items.map(({ n, ...r }) => (
                  <div className="flex flex-wrap items-center gap-2 py-2" key={n.id}>
                    <Link className="font-semibold text-accent underline" to="/e/$key" params={{ key: n.key }}>
                      {n.name}
                    </Link>
                    <span>{n.team}</span>
                    {checks.map(
                      (k) =>
                        r[k] && (
                          <span key={k} className="ux-tag">
                            {labels[k]}
                          </span>
                        ),
                    )}
                    <Link className="ml-auto text-accent underline" to="/architecture/map" search={{ node: n.key }}>
                      {t("analysis.seeMap")}
                    </Link>
                  </div>
                ))}
              </div>
            </>
          )}
        </section>
      )}
    </div>
  );
}

export function Matrix({ list, pick }: { list: Capability[]; pick: (id: string) => void }) {
  const t = useT();
  const [search, setSearch] = useState(""),
    [gaps, setGaps] = useState(false);
  const rows = list.filter(
    (c) =>
      (!gaps || !c.owner_unit || !c.applications.some((a) => !a.retired)) &&
      [c.name, c.code, c.owner_unit, ...c.assets.map((a) => a.name), ...c.applications.flatMap((a) => [a.name, a.team])]
        .join(" ")
        .toLowerCase()
        .includes(search.toLowerCase().trim()),
  );
  const slice = usePages(rows, JSON.stringify([search, gaps]), 25);
  return (
    <details className="rounded border border-hair p-3 text-[13px]">
      <summary className="cursor-pointer font-semibold">{t("ea.coverage.matrix")}</summary>
      <div className="my-2 flex flex-wrap items-center gap-3">
        <input
          className="field min-w-0 flex-1"
          aria-label={t("ea.coverage.lookup")}
          placeholder={t("ea.coverage.lookup")}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <label>
          <input type="checkbox" checked={gaps} onChange={(e) => setGaps(e.target.checked)} />{" "}
          {t("ea.coverage.unowned")}
        </label>
        <b>
          {rows.length} / {list.length}
        </b>
      </div>
      {slice.controls}
      <div className="max-h-96 divide-y divide-hair overflow-auto">
        {slice.items.map((c) => (
          <div key={c.id} className="grid gap-1 py-2 md:grid-cols-3">
            <div>
              <button className="font-semibold text-accent underline" onClick={() => pick(c.id)}>
                {c.path.join(" / ") || c.name}
              </button>
              <div className="text-muted">{c.owner_unit || t("ea.coverage.owner")}</div>
            </div>
            <div>
              {c.assets.map((a) => (
                <Link className="block text-accent underline" key={a.id} to="/e/$key" params={{ key: a.key }}>
                  {a.name}
                </Link>
              ))}
              {!c.assets.length && t("ea.coverage.noAsset")}
            </div>
            <div>
              {c.applications
                .filter((a) => !a.retired)
                .map((a) => (
                  <Link className="block text-accent underline" key={a.id} to="/e/$key" params={{ key: a.key }}>
                    {a.name} · {a.team || t("ea.coverage.owner")}
                  </Link>
                ))}
              {!c.applications.some((a) => !a.retired) && t("ea.coverage.noDirect")}
            </div>
          </div>
        ))}
      </div>
    </details>
  );
}
