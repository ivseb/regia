import { useEffect, useState } from "react";
import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { eaApi, type DiagramAction, type DiagramLayout, type DiagramView, type GraphNode } from "../../api/eaApi";
import { ErrorNote } from "../../components/ui";
import { useMe } from "../../shell";
import { readsWholeOrg } from "../../lib/orgReach";
import { Select } from "../../components/select";
import type { Pos } from "./graphModel";

export function useDiagramAction(diagram: DiagramView, version: number, reload: () => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (a: Omit<DiagramAction, "version">) => eaApi.diagramAction(diagram.id, { ...a, version }),
    onSuccess: (d) => {
      qc.setQueryData(["ea", "diagram", d.id], d);
      qc.invalidateQueries({ queryKey: ["ea"] });
      reload();
    },
  });
}
type Action = ReturnType<typeof useDiagramAction>;
export function RecordPanel({
  d,
  action,
  dirty,
  edit,
}: {
  d: DiagramView;
  action: Action;
  dirty: boolean;
  edit: boolean;
}) {
  const t = useT(),
    [ref, setRef] = useState("");
  const blocked = dirty || action.isPending;
  return (
    <div className="flex flex-col gap-2 text-[13px]">
      <details className="rounded border border-hair px-3 py-2">
        <summary className="cursor-pointer font-semibold">
          {t("ea.proposal.versions")} · v{d.version}
        </summary>
        <p className="my-2 text-muted">{t("ea.proposal.versionHelp")}</p>
        {!d.revisions?.length && <span>{t("ea.proposal.noHistory")}</span>}
        <div className="max-h-60 overflow-y-auto">
          {d.revisions?.map((r) => (
            <div key={r.version} className="border-t border-hair py-2">
              <strong>
                v{r.version} · {r.name}
              </strong>
              <div>
                {r.updated_by} · {new Date(r.updated_at).toLocaleString()}
              </div>
              {edit && (
                <button
                  className="text-accent underline"
                  disabled={blocked}
                  onClick={() =>
                    confirm(t("ea.proposal.restoreHelp")) && action.mutate({ action: "restore", revision: r.version })
                  }
                >
                  {t("ea.proposal.restore")}
                </button>
              )}
            </div>
          ))}
        </div>
      </details>
      <details className="rounded border border-hair px-3 py-2" open={!!d.refs?.length}>
        <summary className="cursor-pointer font-semibold">
          {t("ea.proposal.related")} · {d.refs?.length ?? 0}
        </summary>
        {d.refs?.map((r) => (
          <div key={r.key} className="mt-2">
            <Link className="text-accent underline" to="/e/$key" params={{ key: r.key }}>
              {r.key} · {r.title}
            </Link>{" "}
            <small>{r.type}</small>{" "}
            {edit && (
              <button
                className="text-muted underline"
                disabled={blocked}
                onClick={() => action.mutate({ action: "unlink", ref: r.key })}
              >
                {t("ea.proposal.removeRef")}
              </button>
            )}
          </div>
        ))}
        {edit && (
          <form
            className="mt-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (!blocked && ref.trim()) action.mutate({ action: "link", ref: ref.trim() });
            }}
          >
            <label className="flex flex-col gap-1">
              {t("ea.proposal.refKey")}
              <input
                required
                className="field"
                placeholder="DEM-12"
                value={ref}
                onChange={(e) => setRef(e.target.value)}
              />
            </label>
            <button className="btn mt-2" disabled={blocked}>
              {t("ea.proposal.link")}
            </button>
          </form>
        )}
      </details>
      {dirty && <span className="text-muted">{t("ea.proposal.saveFirst")}</span>}
      <ErrorNote error={action.error} />
    </div>
  );
}

export function RelatedDiagrams({ refKey, via }: { refKey: string; via?: boolean }) {
  const t = useT();
  // I diagrammi dell'architettura sono dell'organizzazione: li legge chi la legge tutta, come il server.
  const wholeOrg = readsWholeOrg(useMe().data);
  const q = useQuery({
    queryKey: ["ea", "related", refKey],
    queryFn: () => eaApi.relatedDiagrams(refKey),
    enabled: wholeOrg,
    staleTime: 60000,
    retry: false,
  });
  if (!q.data?.items?.length) return null;
  return (
    <div className="flex flex-wrap items-center gap-2 text-[13px]">
      <b>{via ? t("ea.proposal.viaRelease") + " · " + refKey : t("ea.proposal.views")}</b>
      {q.data.items.map((d) => (
        <Link className="text-accent underline" to="/architecture/diagrams/$id" params={{ id: d.id }} key={d.id}>
          {d.name} · v{d.version}
        </Link>
      ))}
    </div>
  );
}
// Cerca la prima casella libera attorno al centro anche dopo trascinamenti manuali.
export function nextPosition(nodes: Pos[], center: Pos): Pos {
  if (!nodes.length) return { x: Math.round(center.x - 130), y: Math.round(center.y) };
  if (nodes.length === 1 && Math.abs(center.x - 130 - nodes[0].x) < 2)
    return { x: Math.round(center.x + 130), y: Math.round(center.y) };
  for (let ring = 0; ; ring++) {
    for (let offset = 0; offset <= 2 * ring; offset++) {
      const row = offset % 2 === 0 ? offset / 2 : -Math.ceil(offset / 2);
      const col = ring - Math.abs(row);
      for (const x of col ? [col, -col] : [0]) {
        const candidate = { x: Math.round(center.x + x * 260), y: Math.round(center.y + row * 116) };
        if (nodes.every((n) => Math.abs(n.x - candidate.x) >= 204 || Math.abs(n.y - candidate.y) >= 94))
          return candidate;
      }
    }
  }
}

type Props = {
  layout: DiagramLayout;
  update: (fn: (l: DiagramLayout) => DiagramLayout) => void;
  nodeData: Map<string, GraphNode>;
  center: () => Pos;
  selected: string | null;
  select: (id: string | null) => void;
  action: Action;
  dirty: boolean;
  mode: string;
  edit: boolean;
};
export function Proposal({ layout: l, update, nodeData, center, selected, select, action, dirty, mode, edit }: Props) {
  const t = useT();
  const [title, setTitle] = useState(""),
    [shape, setShape] = useState("application"),
    [group, setGroup] = useState("");
  const [from, setFrom] = useState(""),
    [to, setTo] = useState(""),
    [verb, setVerb] = useState("");
  const [code, setCode] = useState(""),
    [match, setMatch] = useState(""),
    [rel, setRel] = useState("");
  const types = useQuery({
    queryKey: ["ea", "relation-types"],
    queryFn: eaApi.relationTypes,
    enabled: edit && mode === "compare",
  });
  useEffect(() => {
    setMatch("");
    setCode("");
  }, [selected]);
  const proposals = l.nodes.filter((n) => !!n.shape);
  const sel = proposals.find((n) => n.id === selected);
  const edges = l.proposals ?? [];
  const name = (id: string) => nodeData.get(id)?.name ?? proposals.find((n) => n.id === id)?.title ?? "—";
  const names = l.nodes.map((n) => (
    <option key={n.id} value={n.id}>
      {name(n.id)}
    </option>
  ));
  const dirtyOrBusy = dirty || action.isPending;
  const locations = {
    application: t("ea.proposal.app"),
    service: t("ea.proposal.service"),
    database: t("ea.diagramModes.db"),
    process: t("ea.proposal.process"),
    actor: t("ea.proposal.role"),
  };
  const allowed =
    l.nodes.some((n) => n.id === from) &&
    l.nodes.some((n) => n.id === to) &&
    from !== to &&
    verb.trim() &&
    !edges.some((e) => e.source === from && e.target === to);
  if (mode === "catalog") return null;
  return (
    <section className="flex min-w-0 flex-col gap-2 text-[13px] [overflow-wrap:anywhere]">
      {mode === "draft" && edit ? (
        <>
          <b>{t("ea.proposal.newShape")}</b>
          <form
            className="flex flex-col gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (!title.trim()) return;
              const p = center(),
                id = "p-" + crypto.randomUUID();
              const spot = nextPosition(l.nodes, p);
              update((x) => ({
                ...x,
                nodes: [...x.nodes, { id, ...spot, shape, title: title.trim(), group: group.trim() }],
              }));
              setTitle("");
              select(id);
            }}
          >
            <label>
              {t("ea.proposal.shape")}
              <Select className="field w-full" value={shape} onChange={(e) => setShape(e.target.value)}>
                {Object.entries(locations).map(([v, n]) => (
                  <option key={v} value={v}>
                    {n}
                  </option>
                ))}
              </Select>
            </label>
            <input
              className="field"
              aria-label={t("ea.proposal.nodeName")}
              placeholder={t("ea.proposal.nodeName")}
              required
              maxLength={54}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
            <input
              className="field"
              placeholder={t("ea.proposal.group")}
              aria-label={t("ea.proposal.group")}
              maxLength={24}
              value={group}
              onChange={(e) => setGroup(e.target.value)}
            />
            <button className="btn" type="submit">
              {t("ea.proposal.insert")}
            </button>
          </form>
          {sel && (
            <div className="grid gap-1 rounded border border-hair p-2">
              <label>
                {t("ea.proposal.editShape")}
                <input
                  className="field w-full"
                  value={sel.title}
                  maxLength={54}
                  onChange={(e) =>
                    update((x) => ({
                      ...x,
                      nodes: x.nodes.map((n) => (n.id === sel.id ? { ...n, title: e.target.value } : n)),
                    }))
                  }
                />
              </label>
              <label>
                {t("ea.proposal.group")}
                <input
                  className="field w-full"
                  value={sel.group ?? ""}
                  maxLength={24}
                  onChange={(e) =>
                    update((x) => ({
                      ...x,
                      nodes: x.nodes.map((n) => (n.id === sel.id ? { ...n, group: e.target.value } : n)),
                    }))
                  }
                />
              </label>
              <button
                className="self-start text-danger underline"
                onClick={() => {
                  update((x) => ({ ...x, nodes: x.nodes.filter((n) => n.id !== sel.id) }));
                  select(null);
                }}
              >
                {t("ea.proposal.removeShape")}
              </button>
            </div>
          )}
          <b>{t("ea.proposal.connect")}</b>
          <form
            className="grid gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (!allowed) return;
              update((x) => ({ ...x, proposals: [...edges, { source: from, target: to, label: verb.trim() }] }));
              setVerb("");
            }}
          >
            <Select
              aria-label={t("ea.proposal.from")}
              className="field"
              value={from}
              onChange={(e) => setFrom(e.target.value)}
            >
              <option value="">{t("ea.proposal.from")}</option>
              {names}
            </Select>
            <input
              className="field"
              maxLength={62}
              aria-label={t("ea.proposal.verb")}
              placeholder={t("ea.proposal.verbHint")}
              value={verb}
              onChange={(e) => setVerb(e.target.value)}
            />
            <Select
              aria-label={t("ea.proposal.to")}
              className="field"
              value={to}
              onChange={(e) => setTo(e.target.value)}
            >
              <option value="">{t("ea.proposal.to")}</option>
              {names}
            </Select>
            <button className="btn" type="submit" disabled={!allowed}>
              {t("ea.proposal.arrow")}
            </button>
          </form>
          {selected && l.nodes.some((n) => n.id === selected) && (
            <div className="flex gap-2">
              <button className="text-accent underline" onClick={() => setFrom(selected)}>
                {t("ea.proposal.start")}
              </button>
              <button className="text-accent underline" onClick={() => setTo(selected)}>
                {t("ea.proposal.end")}
              </button>
            </div>
          )}
        </>
      ) : null}
      <b>{t("ea.proposal.delta")}</b>
      <p className="m-0 text-muted">
        {t("ea.proposal.newNodes")} <strong>{proposals.length}</strong> · {t("ea.proposal.newEdges")}{" "}
        <strong>{edges.length}</strong>
      </p>
      {proposals.map((n) => (
        <button
          key={n.id}
          className="break-words text-left text-accent underline"
          onClick={() => {
            setMatch("");
            setCode("");
            select(n.id);
          }}
        >
          + {n.title} · {locations[n.shape as keyof typeof locations]} {n.group}
        </button>
      ))}
      {mode === "compare" && edit && (
        <>
          <p className="m-0 text-muted">{t("ea.proposal.selectNew")}</p>
          {sel?.shape === "application" && (
            <div className="flex flex-col gap-2 rounded border border-rule p-2">
              <b>{sel.title}</b>
              <Select
                className="field"
                value={match}
                onChange={(e) => setMatch(e.target.value)}
                aria-label={t("ea.proposal.exists")}
              >
                <option value="">{t("ea.proposal.exists")}</option>
                {[...nodeData.values()]
                  .filter((n) => n.type === "application" && !l.nodes.some((x) => x.id === n.id))
                  .map((n) => (
                    <option key={n.id} value={n.id}>
                      {n.name} · {n.key}
                    </option>
                  ))}
              </Select>
              <button
                disabled={!match || dirtyOrBusy}
                className="btn"
                onClick={() => action.mutate({ action: "match", node: sel.id, ref: match })}
              >
                {t("ea.proposal.match")}
              </button>
              <input
                className="field"
                aria-label={t("ea.proposal.code")}
                placeholder={t("ea.proposal.code")}
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
              <button
                disabled={!code.trim() || dirtyOrBusy || !!match}
                className="btn"
                onClick={() =>
                  confirm(t("ea.proposal.confirmApp") + " " + sel.title + " · " + code) &&
                  action.mutate({ action: "application", node: sel.id, code })
                }
              >
                {t("ea.proposal.create")}
              </button>
            </div>
          )}
          {edges.some((e) => nodeData.has(e.source) && nodeData.has(e.target)) && (
            <Select
              className="field"
              value={rel}
              aria-label={t("ea.proposal.rel")}
              onChange={(e) => setRel(e.target.value)}
            >
              <option value="">{t("ea.proposal.rel")}</option>
              {types.data?.items
                .filter((t) => !t.archived && t.category === "dependency")
                .map((t) => (
                  <option key={t.key} value={t.key}>
                    {t.outward_name}
                  </option>
                ))}
            </Select>
          )}
        </>
      )}
      {edges.map((e, i) => (
        <div className="border-t border-hair pt-2" key={i}>
          <b>{name(e.source)}</b> → {e.label} → <b>{name(e.target)}</b>
          {edit &&
            (mode === "draft" ? (
              <button
                className="ml-1 text-danger underline"
                onClick={() => update((x) => ({ ...x, proposals: edges.filter((_, k) => k !== i) }))}
              >
                {t("ea.proposal.removeArrow")}
              </button>
            ) : nodeData.has(e.source) && nodeData.has(e.target) ? (
              <button
                disabled={!rel || dirtyOrBusy}
                className="block text-accent underline"
                onClick={() =>
                  confirm(
                    t("ea.proposal.confirmRel") +
                      " " +
                      name(e.source) +
                      " → " +
                      (types.data?.items.find((k) => k.key === rel)?.outward_name ?? rel) +
                      " → " +
                      name(e.target),
                  ) && action.mutate({ action: "relation", edge: e, relation: rel })
                }
              >
                {t("ea.proposal.publish")}
              </button>
            ) : (
              <p className="m-0 text-muted">{t("ea.proposal.needBoth")}</p>
            ))}
        </div>
      ))}
    </section>
  );
}
