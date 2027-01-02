import { moduleOn } from "../../modules";
// Piano dei test (/test?space=&folder=&q=&kind=): cartelle ad albero a sinistra, casi a destra; sul
// telefono la cartella si sceglie da un elenco sopra i casi. «Nuovo caso» crea il caso e apre la
// sua pagina, dove si scrivono i passi.
import { useMemo, useState, type ReactElement } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, useSingleSubmission } from "../../components/ui";
import { useHistoryPage } from "../../components/HistoryPages";
import { useT } from "../../i18n/react";
import { PageHeader, useMe } from "../../shell";
import { Dialog, pickSpace } from "../../components/work-ui";
import { lastSpace, rememberSpace, workApi } from "../../api/workApi";
import { folderChildren, folderPathOf, folderTotal, testingApi, type Folder, type Plan } from "../../api/testingApi";
import { KindTag, OutcomeTag, RoleNote, TestNav } from "./ui";
import { useAddressDraft } from "../../lib/useAddressDraft";

export type TestPlanSearch = { space?: string; folder?: string; q?: string; kind?: string; verifies?: string };

const PAGE = 50;

export function TestPlanPage({ search }: { search: TestPlanSearch }) {
  const t = useT();
  const nav = useNavigate();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  const isAdmin = perms.includes("*") || perms.includes("tenant.admin") || perms.includes("testing.admin");
  const spaces = useQuery({ queryKey: ["testing", "spaces"], queryFn: testingApi.spaces });
  const list = spaces.data?.items ?? [];
  // Senza scelta: l'ultimo team scelto (lo stesso di Board e Backlog), poi il primo team di cui la persona è
  // membro, poi il primo dell'elenco.
  const work = useQuery({
    queryKey: ["work", "spaces"],
    queryFn: workApi.spaces,
    enabled: moduleOn(me, "work"),
    staleTime: 60_000,
  });
  const mineKeys = new Set((work.data?.items ?? []).filter((s) => s.mine).map((s) => s.key));
  // Senza scelta esplicita si apre uno spazio che ha casi: aprire sul piano vuoto del primo team
  // faceva pensare che non ci fosse niente da fare.
  const withCases = (k?: string) => !!k && (list.find((s) => s.key === k)?.cases ?? 0) > 0;
  const ranked = [...list].sort((a, b) => Number(b.cases > 0) - Number(a.cases > 0));
  const last = lastSpace();
  const space = pickSpace(
    ranked.map((s) => ({ key: s.key, mine: mineKeys.has(s.key) && s.cases > 0 })),
    search.space,
    withCases(last) ? last : undefined,
  );
  const folder = search.folder ?? "";
  const [text, setText] = useAddressDraft(search.q ?? "");
  const kind = search.kind ?? "";
  const filters = { space: space!, folder, deep: folder !== "" && folder !== "none", q: search.q, kind };
  const pages = useHistoryPage(filters, PAGE);
  const plan = useQuery({
    queryKey: ["testing", "plan", space, filters, pages.params],
    queryFn: () => testingApi.plan({ ...filters, ...pages.params }),
    enabled: !!space,
    // Cambiando pagina o filtro restano cartelle e casi di prima finché arrivano i nuovi; un altro spazio no.
    placeholderData: (prev, query) => (query?.queryKey[2] === space ? prev : undefined),
  });
  const go = (patch: Partial<TestPlanSearch>) =>
    nav({ to: "/test", search: (s: TestPlanSearch) => ({ ...s, ...patch }), replace: true });
  const [creating, setCreating] = useState(false);
  const d = plan.data;
  const notReady = (plan.error as { code?: string } | null)?.code === "validation.testing.not_ready";

  return (
    <div>
      <PageHeader
        aiuto={t("testing.plan.intro")}
        path={t("testing.path")}
        title={t("testing.plan.title")}
        actions={
          d?.can.write ? (
            <button type="button" className="btn btn-primary" onClick={() => setCreating(true)}>
              {t("testing.case.new")}
            </button>
          ) : undefined
        }
      />
      <div className="flex flex-col gap-4 px-4 pb-8 md:px-7">
        <TestNav active="plan" />
        {/* Chi arriva da ALM cerca «Nuovo piano»: qui il piano sono le cartelle. */}
        <p className="m-0 max-w-3xl" data-testid="piano-cartelle">
          {t("testing.plans.piano.folders")}
        </p>
        {d && !d.can.write && (
          <RoleNote
            text={
              perms.includes("testing.execute") ? t("testing.plans.piano.writeOnly") : t("testing.plans.piano.viewOnly")
            }
          />
        )}
        {spaces.isPending && <Loading />}
        <ErrorNote error={spaces.error} />
        {spaces.data && list.length === 0 && <p className="m-0 text-muted">{t("testing.plan.noSpaces")}</p>}
        {notReady && <SetupNote admin={isAdmin} />}
        {list.length > 1 && (
          <label className="flex max-w-xs flex-col gap-1">
            <span className="label">{t("testing.plan.space")}</span>
            <Select
              className="field"
              value={space ?? ""}
              onChange={(e) => {
                rememberSpace(e.target.value);
                go({ space: e.target.value, folder: undefined });
              }}
            >
              {list.map((s) => (
                <option key={s.key} value={s.key}>
                  {s.name} ({s.key})
                </option>
              ))}
            </Select>
          </label>
        )}
        {plan.isPending && space && <Loading />}
        {!notReady && <ErrorNote error={plan.error} />}
        {d && (
          <div className="grid gap-5 md:grid-cols-[260px_minmax(0,1fr)]">
            <FolderTree plan={d} active={folder} onPick={(id) => go({ folder: id || undefined })} />
            <section className="flex min-w-0 flex-col gap-2" aria-label={t("testing.plan.cases")}>
              <form
                className="flex flex-wrap items-end gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  go({ q: text.trim() || undefined });
                }}
              >
                <label className="flex min-w-[12rem] flex-1 flex-col gap-1">
                  <span className="label">{t("testing.plan.search")}</span>
                  <input
                    className="field"
                    type="search"
                    value={text}
                    onChange={(e) => setText(e.target.value)}
                    placeholder={t("testing.plan.searchHint")}
                  />
                </label>
                <label className="flex flex-col gap-1">
                  <span className="label">{t("testing.plan.kind")}</span>
                  <Select className="field" value={kind} onChange={(e) => go({ kind: e.target.value || undefined })}>
                    <option value="">{t("testing.plan.kindAll")}</option>
                    <option value="manual">{t("testing.kind.manual")}</option>
                    <option value="automated">{t("testing.kind.automated")}</option>
                  </Select>
                </label>
                <button className="btn">{t("testing.plan.find")}</button>
              </form>
              <SectionTitle
                aside={
                  <span className="text-[12px] text-muted tabular">{t("testing.plan.count", { count: d.total })}</span>
                }
              >
                {folder === ""
                  ? t("testing.folder.all")
                  : folder === "none"
                    ? t("testing.folder.none")
                    : folderPathOf(folder, new Map(d.folders.map((f) => [f.id, f])))}
              </SectionTitle>
              {d.total === 0 && (
                <p className="m-0 text-muted">
                  {t(search.q || kind ? "testing.plan.none_filtered" : "testing.plan.empty")}
                </p>
              )}
              <ul className="m-0 flex list-none flex-col p-0">
                {d.items.map((c) => (
                  <li key={c.id} className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-hair py-2">
                    <Link
                      to="/e/$key"
                      params={{ key: c.key }}
                      className="shrink-0 font-mono text-[12px] text-accent no-underline hover:underline"
                    >
                      {c.key}
                    </Link>
                    <Link
                      to="/e/$key"
                      params={{ key: c.key }}
                      className="min-w-0 flex-[1_1_12rem] break-words text-fg no-underline hover:underline"
                    >
                      {c.title}
                    </Link>
                    <span className="flex flex-wrap items-baseline gap-2 text-[12px] text-muted">
                      <KindTag kind={c.kind} />
                      <span>{t("testing.plan.steps", { count: c.steps })}</span>
                      {c.covers > 0 && <span>{t("testing.plan.covers", { count: c.covers })}</span>}
                      <span>{c.state}</span>
                      <OutcomeTag outcome={c.last_outcome} />
                    </span>
                  </li>
                ))}
              </ul>
              {d.total > PAGE && pages.controls(d.total, plan.isFetching)}
            </section>
          </div>
        )}
      </div>
      {/* «Scrivi un caso di test» sulla pagina di una story o di un requisito arriva qui con l'elemento da verificare. */}
      {(creating || !!search.verifies) && d?.can.write && (
        <NewCaseDialog
          plan={d}
          folder={folder}
          verified={search.verifies}
          onClose={() => {
            setCreating(false);
            if (search.verifies) go({ verifies: undefined });
          }}
        />
      )}
    </div>
  );
}

function SetupNote({ admin }: { admin: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const m = useMutation({
    mutationFn: testingApi.setup,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["testing"] }),
  });
  return (
    <div className="flex max-w-2xl flex-col gap-2 border border-rule p-3">
      <p className="m-0">{t("testing.setup.text")}</p>
      {admin ? (
        <button type="button" className="btn btn-primary self-start" disabled={m.isPending} onClick={() => m.mutate()}>
          {t("testing.setup.go")}
        </button>
      ) : (
        <p className="m-0 text-muted">{t("testing.setup.ask")}</p>
      )}
      <ErrorNote error={m.error} />
    </div>
  );
}

/** Albero delle cartelle con i casi, più «Tutti» e «Senza cartella»; sul telefono un elenco a scelta. */
function FolderTree({ plan, active, onPick }: { plan: Plan; active: string; onPick: (id: string) => void }) {
  const t = useT();
  const children = useMemo(() => folderChildren(plan.folders), [plan.folders]);
  const byId = useMemo(() => new Map(plan.folders.map((f) => [f.id, f])), [plan.folders]);
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<Folder | null>(null);
  const cur = active && active !== "none" ? byId.get(active) : undefined;
  const row = (id: string, label: string, n: number, depth = 0) => (
    <li key={id || "all"}>
      <button
        type="button"
        className={`flex w-full items-baseline gap-2 py-1 pr-1 text-left text-[13px] hover:text-accent ${active === id ? "bg-sel font-semibold" : ""}`}
        style={{ paddingLeft: `${0.25 + depth * 0.9}rem` }}
        aria-current={active === id ? "true" : undefined}
        onClick={() => onPick(id)}
      >
        <span className="min-w-0 flex-1 break-words">{label}</span>
        <span className="shrink-0 text-[11.5px] text-muted tabular">{n}</span>
      </button>
    </li>
  );
  const walk = (parent: string | null, depth: number): ReactElement[] =>
    (children.get(parent) ?? []).flatMap((f) => [
      row(f.id, f.name, folderTotal(f.id, children, byId), depth),
      ...walk(f.id, depth + 1),
    ]);
  const noFolder = Math.max(0, plan.space.cases - plan.folders.reduce((a, f) => a + f.cases, 0));
  return (
    <aside className="flex flex-col gap-2" aria-label={t("testing.folder.tree")}>
      <label className="flex flex-col gap-1 md:hidden">
        <span className="label">{t("testing.folder.pick")}</span>
        <Select className="field" value={active} onChange={(e) => onPick(e.target.value)}>
          <option value="">{t("testing.folder.all")}</option>
          <option value="none">{t("testing.folder.none")}</option>
          {plan.folders.map((f) => (
            <option key={f.id} value={f.id}>
              {folderPathOf(f.id, byId)}
            </option>
          ))}
        </Select>
      </label>
      <ul className="m-0 hidden list-none flex-col border-l-2 border-hair p-0 md:flex">
        {row("", t("testing.folder.all"), plan.space.cases)}
        {row("none", t("testing.folder.none"), noFolder)}
        {walk(null, 0)}
      </ul>
      {plan.can.write && (
        <div className="flex flex-wrap gap-2">
          <button type="button" className="btn py-1 text-[12.5px]" onClick={() => setAdding(true)}>
            {cur ? t("testing.folder.newSub") : t("testing.folder.new")}
          </button>
          {cur && (
            <button type="button" className="btn py-1 text-[12.5px]" onClick={() => setEditing(cur)}>
              {t("testing.folder.edit")}
            </button>
          )}
        </div>
      )}
      {adding && <FolderDialog space={plan.space.key} parent={cur ?? null} onClose={() => setAdding(false)} />}
      {editing && (
        <FolderDialog
          space={plan.space.key}
          folder={editing}
          folders={plan.folders}
          onClose={() => setEditing(null)}
          onDeleted={() => onPick("")}
        />
      )}
    </aside>
  );
}

function FolderDialog({
  space,
  parent,
  folder,
  folders = [],
  onClose,
  onDeleted,
}: {
  space: string;
  parent?: Folder | null;
  folder?: Folder;
  folders?: Folder[];
  onClose: () => void;
  onDeleted?: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [name, setName] = useState(folder?.name ?? "");
  // Dove sta la cartella: dentro quale e prima di quale sorella (vuoto = in fondo). Non sotto sé stessa né sotto una figlia.
  const children = useMemo(() => folderChildren(folders), [folders]);
  const byId = useMemo(() => new Map(folders.map((f) => [f.id, f])), [folders]);
  const own = useMemo(() => {
    const out = new Set<string>();
    const walk = (id: string) => {
      out.add(id);
      for (const c of children.get(id) ?? []) if (!out.has(c.id)) walk(c.id);
    };
    if (folder) walk(folder.id);
    return out;
  }, [children, folder]);
  const startParent = folder?.parent_id ?? "";
  const startBefore = useMemo(() => {
    const list = children.get(folder?.parent_id ?? null) ?? [];
    const i = list.findIndex((f) => f.id === folder?.id);
    return i >= 0 ? (list[i + 1]?.id ?? "") : "";
  }, [children, folder]);
  const [parentId, setParentId] = useState(startParent);
  const [before, setBefore] = useState(startBefore);
  const siblings = (children.get(parentId || null) ?? []).filter((f) => f.id !== folder?.id);
  const done = () => {
    void qc.invalidateQueries({ queryKey: ["testing"] });
    onClose();
  };
  const save = useSingleSubmission({
    mutationFn: async () => {
      if (!folder) return testingApi.createFolder(space, name.trim(), parent?.id);
      const moved = parentId !== startParent || before !== startBefore;
      if (!moved) return testingApi.updateFolder(folder.id, { name: name.trim() });
      // Le sorelle si rinumerano nell'ordine scelto, così «prima di» non dipende da numeri uguali.
      const at = before ? siblings.findIndex((f) => f.id === before) : -1;
      const idx = at >= 0 ? at : siblings.length;
      const saved = await testingApi.updateFolder(folder.id, {
        name: name.trim(),
        ...(parentId !== startParent ? { parent_id: parentId } : {}),
        position: idx,
      });
      const order = [...siblings.slice(0, idx), folder, ...siblings.slice(idx)];
      for (const [i, f] of order.entries())
        if (f.id !== folder.id && f.position !== i) await testingApi.updateFolder(f.id, { position: i });
      return saved;
    },
    onSuccess: done,
  });
  const del = useMutation({
    mutationFn: () => testingApi.deleteFolder(folder!.id),
    onSuccess: () => {
      onDeleted?.();
      done();
    },
  });
  const title = folder
    ? t("testing.folder.editTitle", { name: folder.name })
    : parent
      ? t("testing.folder.newSubTitle", { name: parent.name })
      : t("testing.folder.newTitle");
  return (
    <Dialog title={title} onClose={onClose}>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.folder.name")}</span>
          <input className="field" required maxLength={200} value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        {folder && folders.length > 1 && (
          <>
            <label className="flex flex-col gap-1">
              <span className="label">{t("testing.folder.inside")}</span>
              <Select
                className="field"
                value={parentId}
                onChange={(e) => (setParentId(e.target.value), setBefore(""))}
                data-testid="cartella-dentro"
              >
                <option value="">{t("testing.folder.rootOption")}</option>
                {folders
                  .filter((f) => !own.has(f.id))
                  .map((f) => (
                    <option key={f.id} value={f.id}>
                      {folderPathOf(f.id, byId)}
                    </option>
                  ))}
              </Select>
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("testing.folder.position")}</span>
              <Select
                className="field"
                value={before}
                onChange={(e) => setBefore(e.target.value)}
                data-testid="cartella-posizione"
              >
                <option value="">{t("testing.folder.atEnd")}</option>
                {siblings.map((f) => (
                  <option key={f.id} value={f.id}>
                    {t("testing.folder.beforeFolder", { name: f.name })}
                  </option>
                ))}
              </Select>
            </label>
          </>
        )}
        <ErrorNote error={save.error ?? del.error} />
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary min-h-[44px]" disabled={save.isPending || !name.trim()}>
            {t("testing.common.save")}
          </button>
          <button type="button" className="btn min-h-[44px]" onClick={onClose}>
            {t("testing.common.cancel")}
          </button>
          {folder && (
            <button
              type="button"
              className="btn ml-auto min-h-[44px] text-danger"
              disabled={del.isPending}
              onClick={() => del.mutate()}
            >
              {t("testing.folder.delete")}
            </button>
          )}
        </div>
        {folder && <p className="m-0 text-[12px] text-muted">{t("testing.folder.deleteHint")}</p>}
      </form>
    </Dialog>
  );
}

function NewCaseDialog({
  plan,
  folder,
  verified = "",
  onClose,
}: {
  plan: Plan;
  folder: string;
  verified?: string;
  onClose: () => void;
}) {
  const t = useT();
  const nav = useNavigate();
  const qc = useQueryClient();
  const byId = useMemo(() => new Map(plan.folders.map((f) => [f.id, f])), [plan.folders]);
  const [title, setTitle] = useState("");
  const [folderId, setFolderId] = useState(folder && folder !== "none" ? folder : "");
  const [kind, setKind] = useState<"manual" | "automated">("manual");
  const [app, setApp] = useState("");
  const [verifies, setVerifies] = useState(verified);
  const m = useSingleSubmission({
    mutationFn: () =>
      testingApi.createCase({
        space: plan.space.key,
        title: title.trim(),
        folder_id: folderId || undefined,
        kind,
        application: app || undefined,
        verifies: verifies ? [verifies] : undefined,
      }),
    onSuccess: (c) => {
      void qc.invalidateQueries({ queryKey: ["testing"] });
      void nav({ to: "/e/$key", params: { key: c.key } });
    },
  });
  return (
    <Dialog title={t("testing.case.newTitle", { space: plan.space.name })} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.case.title")}</span>
          <input className="field" required maxLength={500} value={title} onChange={(e) => setTitle(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.case.folder")}</span>
          <Select className="field" value={folderId} onChange={(e) => setFolderId(e.target.value)}>
            <option value="">{t("testing.folder.none")}</option>
            {plan.folders.map((f) => (
              <option key={f.id} value={f.id}>
                {folderPathOf(f.id, byId)}
              </option>
            ))}
          </Select>
        </label>
        <fieldset className="m-0 flex flex-wrap gap-4 border-0 p-0">
          <legend className="label mb-1">{t("testing.case.kind")}</legend>
          {(["manual", "automated"] as const).map((k) => (
            <label key={k} className="flex items-center gap-1.5">
              <input type="radio" name="kind" checked={kind === k} onChange={() => setKind(k)} />
              {k === "manual" ? t("testing.kind.manual") : t("testing.kind.automated")}
            </label>
          ))}
        </fieldset>
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.case.application")}</span>
          <EntitySelect
            kind="application"
            className="field"
            noneLabel={t("testing.case.noApplication")}
            value={app}
            onChange={(v) => setApp(v)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.case.verifies")}</span>
          <EntitySelect
            kind="element"
            types={["story", "epic", "bug", "requirement"]}
            className="field"
            noneLabel={t("testing.case.noVerifies")}
            value={verifies}
            onChange={(v) => setVerifies(v)}
          />
          <span className="text-[12px] text-muted">{t("testing.case.verifiesHint")}</span>
        </label>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary min-h-[44px]" disabled={m.isPending || !title.trim()}>
            {t("testing.case.create")}
          </button>
          <button type="button" className="btn min-h-[44px]" onClick={onClose}>
            {t("testing.common.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
