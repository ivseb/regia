import { DiscoveryText } from "./DiscoveryText";
import { Select } from "../../components/select";
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { call, type Application } from "../../api";
import { ErrorNote, Loading } from "../../components/ui";
import {
  useD,
  day,
  key,
  url,
  proposalText,
  type Desk,
  type Source,
  type Entry,
  type Task,
  type Kind,
  type Proposal,
} from "./model";

function useHistory(d: Desk, id: string, open: boolean) {
  return useQuery({
    queryKey: ["discovery", d.tenant, d.member, d.view.space.id, d.view.space.rev, "history", id],
    enabled: open,
    gcTime: 0,
    staleTime: 0,
    retry: false,
    queryFn: ({ signal }) =>
      call<{ records: Entry[]; sources: Source[] }>(
        "GET",
        url + "/" + d.view.space.id + "/history/" + id,
        undefined,
        undefined,
        signal,
      ),
  });
}
export function SourceForm({
  d,
  source,
  close,
  seed = "",
}: {
  seed?: string;
  d: Desk;
  source?: Source;
  close: () => void;
}) {
  const t = useD();
  const [analyse, setAnalyse] = useState(false);
  const [title, setTitle] = useState(source?.title ?? seed.slice(0, 90)),
    [body, setBody] = useState(source?.body ?? seed);
  const [kind, setKind] = useState<Source["kind"]>(source?.kind ?? (seed ? "note" : "interview")),
    [shared, share] = useState(source ? !source.private : false);
  const [msg, message] = useState(""),
    [loading, load] = useState(false);
  async function read(file: File) {
    load(true);
    message("");
    try {
      const { readBrief } = await import("../brief/brief");
      const doc = await readBrief(file);
      setBody(doc.lines.map((x) => x.text).join("\n"));
      if (!source) setTitle(file.name);
      if (doc.media || doc.embedded || doc.comments) message(t("omit"));
    } catch {
      message(t("fileError"));
    } finally {
      load(false);
    }
  }
  return (
    <form
      className="ds-stack ds-card"
      onSubmit={(ev) => {
        ev.preventDefault();
        d.save(
          {
            action: "source",
            title,
            text: body,
            id: source?.id,
            version: source?.version,
            kind,
            private: !shared,
            consent: shared,
          },
          (r) => {
            if (r.duplicate) message(t("duplicate"));
            else if (analyse && d.view.ai) d.afterSource(r.id + ":" + ((source?.version ?? 0) + 1));
            else close();
          },
        );
      }}
    >
      <h2>{t(source ? "revise" : "newSource")}</h2>
      <p>{t("sourceHint")}</p>
      <label>
        {t("upload")}
        <input
          type="file"
          accept=".docx,.txt,.md"
          disabled={loading}
          onChange={(ev) => {
            const f = ev.target.files?.[0];
            if (f) void read(f);
          }}
        />
      </label>
      {msg && <p role="status">{msg}</p>}
      <div className="ds-pair">
        <label>
          {t("sourceType")}
          <Select
            className="field"
            disabled={!!source}
            value={kind}
            onChange={(ev) => setKind(ev.target.value as Source["kind"])}
          >
            {(["interview", "note", "minutes", "document"] as const).map((k) => (
              <option key={k} value={k}>
                {t(k)}
              </option>
            ))}
          </Select>
        </label>
        <label>
          {t("title")}
          <input
            className="field"
            value={title}
            required
            maxLength={240}
            onChange={(ev) => setTitle(ev.target.value)}
          />
        </label>
      </div>
      <label>
        {t("text")}
        <textarea
          className="field"
          rows={8}
          required
          maxLength={300000}
          value={body}
          onChange={(ev) => setBody(ev.target.value)}
        />
      </label>
      {!source && !body && (
        <button
          type="button"
          className="ds-link ds-fit"
          onClick={() => {
            setTitle(t("interview") + " · Regia");
            setBody(t("example"));
          }}
        >
          {t("demo")}
        </button>
      )}
      <small>{t("accessNote")}</small>
      {source ? (
        <span>{t(shared ? "shared" : "private")}</span>
      ) : (
        <label className="ds-check">
          <input type="checkbox" checked={shared} onChange={(ev) => share(ev.target.checked)} />
          {t("share")}
        </label>
      )}
      {d.view.ai && (
        <label className="ds-check">
          <input type="checkbox" checked={analyse} disabled={d.busy} onChange={(ev) => setAnalyse(ev.target.checked)} />
          {t("autoSave")}
        </label>
      )}
      <div className="ds-flex">
        <button
          className="btn btn-primary"
          disabled={d.busy || loading || !title.trim() || !body.trim() || body.length > 300000}
        >
          {t("save")} · {t(shared ? "shared" : "private")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {t("cancel")}
        </button>
      </div>
    </form>
  );
}
export function SourceRow({ d, f }: { d: Desk; f: Source }) {
  const t = useD(),
    [open, show] = useState(false),
    [editing, edit] = useState(false);
  const history = useHistory(d, f.id, open);
  return (
    <section className="ds-source">
      <button
        className="ds-line ds-trigger"
        aria-expanded={open}
        onClick={() => {
          show(!open);
          edit(false);
        }}
      >
        <span>
          <strong>{f.title}</strong>
          <small>
            {t(f.kind)} · {f.name} · {day(f.at)} · v{f.version}
          </small>
        </span>
        <span className="ds-pill">
          {t(f.private ? "private" : "shared")} {open ? "−" : "+"}
        </span>
      </button>
      {open && (
        <div className="ds-stack">
          <ErrorNote error={history.error} />
          {history.isPending && <Loading />}
          {history.data?.sources.map((s, i) =>
            i === 0 ? (
              <div key={s.version} className="ds-stack">
                {editing ? (
                  <SourceForm
                    d={d}
                    source={s}
                    close={() => {
                      edit(false);
                      show(false);
                    }}
                  />
                ) : (
                  <>
                    <div className="ds-read">{s.body}</div>
                    {d.edit && (s.mine || d.view.space.access === "admin") && (
                      <button type="button" className="btn ds-fit" onClick={() => edit(true)}>
                        {t("revise")}
                      </button>
                    )}
                  </>
                )}
              </div>
            ) : (
              <details key={s.version}>
                <summary>
                  v{s.version} · {day(s.at)}
                </summary>
                <div className="ds-read">{s.body}</div>
              </details>
            ),
          )}
        </div>
      )}
    </section>
  );
}
export function Plan({ tasks }: { tasks: Task[] }) {
  const t = useD();
  if (!tasks.length) return null;
  const dated = tasks.filter((v) => v.start && v.end && v.end >= v.start);
  const start = Math.min(...dated.map((v) => Date.parse(v.start!))),
    end = Math.max(...dated.map((v) => Date.parse(v.end!))) + 86400000;
  return (
    <div className="ds-stack">
      <h3>{t("work")}</h3>
      {tasks.map((v, i) => (
        <div className="ds-task" key={i}>
          <strong>{v.title}</strong>
          <small>{[v.app, v.start, v.end, v.days ? t("days") + " · " + v.days : ""].filter(Boolean).join(" · ")}</small>
          {dated.includes(v) && (
            <div className="ds-track" aria-hidden="true">
              <div
                style={{
                  marginLeft: (100 * (Date.parse(v.start!) - start)) / (end - start) + "%",
                  width: (100 * (Date.parse(v.end!) + 86400000 - Date.parse(v.start!))) / (end - start) + "%",
                }}
              />
            </div>
          )}
        </div>
      ))}
    </div>
  );
}
function AppPicker({ d, value, change }: { d: Desk; value: string; change: (key: string) => void }) {
  const t = useD();
  const [input, type] = useState(""),
    [q, query] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => query(input.trim()), 220);
    return () => clearTimeout(timer);
  }, [input]);
  const result = useQuery({
    queryKey: ["discovery", d.tenant, d.member, "app", q],
    enabled: q.length >= 2,
    gcTime: 0,
    retry: false,
    queryFn: ({ signal }) =>
      call<{ items: Application[] }>(
        "GET",
        "/architecture/applications?limit=8&q=" + encodeURIComponent(q),
        undefined,
        undefined,
        signal,
      ),
  });
  return (
    <div className="ds-stack">
      {value ? (
        <div className="ds-line">
          <strong>{value}</strong>
          <button className="ds-link" type="button" onClick={() => change("")}>
            {t("remove")}
          </button>
        </div>
      ) : (
        <>
          <label>
            {t("appLookup")}
            <input className="field" value={input} onChange={(e) => type(e.target.value)} />
          </label>
          {q === input.trim() &&
            result.data?.items?.map((v) => (
              <button
                key={v.id}
                type="button"
                className="ds-trigger"
                onClick={() => {
                  type("");
                  change(v.key);
                }}
              >
                {v.name} · {v.code || v.key}
              </button>
            ))}
          {result.data?.items?.length === 0 && <small>{t("noMatch")}</small>}
          <ErrorNote error={result.error} />
        </>
      )}
    </div>
  );
}
function WorkEditor({ tasks, set, d }: { d: Desk; tasks: Task[]; set: (a: Task[]) => void }) {
  const t = useD();
  return (
    <div className="ds-stack">
      <h3>{t("work")}</h3>
      {tasks.map((v, i) => {
        const change = (x: Partial<Task>) => set(tasks.map((k, j) => (i === j ? { ...k, ...x } : k)));
        return (
          <section key={i} className="ds-stack ds-inset">
            <div className="ds-pair">
              <label>
                {t("wp")} {i + 1}
                <input
                  required
                  maxLength={150}
                  className="field"
                  value={v.title}
                  onChange={(e) => change({ title: e.target.value })}
                />
              </label>
              {d.view.architecture && <AppPicker value={v.app ?? ""} d={d} change={(app) => change({ app })} />}
              {(["start", "end"] as const).map((k) => (
                <label key={k}>
                  {t(k === "end" ? "finish" : k)}
                  <input
                    type="date"
                    className="field"
                    required={!!v.start || !!v.end}
                    min={k === "end" ? v.start : undefined}
                    value={v[k] ?? ""}
                    onChange={(e) => change({ [k]: e.target.value })}
                  />
                </label>
              ))}
              <label>
                {t("days")}
                <input
                  className="field"
                  type="number"
                  step="0.5"
                  min="0"
                  max="5000"
                  value={v.days ?? ""}
                  onChange={(e) => change({ days: e.target.value ? Number(e.target.value) : undefined })}
                />
              </label>
              <button type="button" className="ds-link" onClick={() => set(tasks.filter((_, k) => k !== i))}>
                {t("remove")}
              </button>
            </div>
          </section>
        );
      })}
      {tasks.length < 25 && (
        <button type="button" className="btn ds-fit" onClick={() => set([...tasks, { title: "" }])}>
          + {t("addTask")}
        </button>
      )}
    </div>
  );
}
export type Draft = { kind: Kind; entry?: Entry; content?: Proposal };
export function Editor({ d, draft, close }: { d: Desk; draft: Draft; close: () => void }) {
  const t = useD(),
    { kind, entry } = draft;
  const [c, set] = useState<Proposal>(() => ({
    ...(draft.content ?? entry?.content ?? { title: kind === "vision" ? t("vision") : "", body: "" }),
    confirmed: false,
  }));
  const [req, requirements] = useState((c.requirements ?? []).join("\n"));
  const change = (p: Partial<Proposal>) => set((old) => ({ ...old, ...p }));
  const sources = d.view.sources.filter((v) => !v.private);
  const send = () =>
    d.save(
      {
        action: "note",
        id: entry?.id,
        version: entry?.version,
        kind,
        content: {
          ...c,
          requirements: req
            .split("\n")
            .map((v) => v.trim())
            .filter(Boolean),
        },
      },
      close,
    );
  return (
    <form
      className="ds-stack ds-card"
      onSubmit={(e) => {
        e.preventDefault();
        send();
      }}
    >
      <div className="ds-line">
        <h2>{t(kind)}</h2>
        <button type="button" className="ds-link" onClick={close}>
          {t("cancel")}
        </button>
      </div>
      <label>
        {t("title")}
        <input
          className="field"
          required
          value={c.title}
          maxLength={160}
          onChange={(e) => change({ title: e.target.value })}
        />
      </label>
      <label>
        {kind === "candidate" ? "BR" : t("text")}
        <textarea
          className="field"
          rows={kind === "vision" ? 12 : 6}
          maxLength={8000}
          required
          value={c.body}
          onChange={(e) => change({ body: e.target.value })}
        />
      </label>
      {(kind === "question" || kind === "decision") && (
        <label>
          {t("answer")}
          <textarea
            className="field"
            maxLength={3500}
            value={c.answer ?? ""}
            onChange={(e) => change({ answer: e.target.value })}
          />
        </label>
      )}
      {(kind === "candidate" || kind === "analysis") && (
        <>
          <label>
            {t("requirements")}
            <textarea className="field" rows={4} value={req} onChange={(e) => requirements(e.target.value)} />
          </label>
          {(["criteria", "impacts", "estimate"] as const).map((k) => (
            <label key={k}>
              {t(k)}
              <textarea
                className="field"
                value={c[k] ?? ""}
                maxLength={k === "estimate" ? 500 : 1300}
                onChange={(e) => change({ [k]: e.target.value })}
              />
            </label>
          ))}
          {kind === "candidate" && <WorkEditor d={d} tasks={c.tasks ?? []} set={(tasks) => change({ tasks })} />}
        </>
      )}
      {sources.length > 0 && (
        <details>
          <summary>
            {t("trace")} · {c.evidence?.length ?? 0}
          </summary>
          {sources.map((s) => {
            const ref = key(s),
              list = c.evidence ?? [];
            return (
              <label className="ds-check" key={ref}>
                <input
                  type="checkbox"
                  checked={list.includes(ref)}
                  onChange={(e) =>
                    change({ evidence: e.target.checked ? [...list, ref] : list.filter((v) => v !== ref) })
                  }
                />
                {s.title} · v{s.version}
              </label>
            );
          })}
        </details>
      )}
      <small>{t("peopleHint")}</small>
      {d.publish && (
        <label className="ds-check">
          <input type="checkbox" checked={!!c.confirmed} onChange={(e) => change({ confirmed: e.target.checked })} />
          {t("confirm")}
        </label>
      )}
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={d.busy || !c.title.trim() || !c.body.trim()}>
          {t("save")} · {t(c.confirmed ? "approved" : "review")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {t("cancel")}
        </button>
      </div>
    </form>
  );
}
export function RecordBody({ c }: { c: Proposal }) {
  const t = useD();
  return (
    <div className="ds-stack">
      <DiscoveryText text={c.body} />
      {c.answer && <div className="ds-inset ds-read">{c.answer}</div>}
      {!!c.requirements?.length && (
        <ul>
          {c.requirements.map((r, i) => (
            <li key={i}>
              <DiscoveryText text={r} />
            </li>
          ))}
        </ul>
      )}
      {(["criteria", "impacts", "estimate"] as const).map(
        (k) =>
          c[k] && (
            <div className="ds-read" key={k}>
              <strong>{t(k)}</strong>
              <DiscoveryText text={c[k]} />
            </div>
          ),
      )}
      <Plan tasks={c.tasks ?? []} />
    </div>
  );
}
export function RecordCard({ d, item, edit }: { d: Desk; item: Entry; edit: (draft: Draft) => void }) {
  const t = useD(),
    [history, show] = useState(false),
    [error, setError] = useState<unknown>();
  const list = useHistory(d, item.id, history),
    c = item.content;
  const obsolete =
    d.view.sources.some((f) => !f.private && f.at > item.at) ||
    d.view.records.some((n) => n.kind === "decision" && n.content.confirmed && n.at > item.at && n.id !== item.id);
  async function exportDocument(kind: "pdf" | "docx") {
    try {
      const root = document.createElement("article");
      for (const [i, v] of [c.title, proposalText(c), c.answer ?? ""].entries()) {
        for (const line of v.split("\n")) {
          const el = document.createElement(i === 0 ? "h1" : "p");
          el.textContent = line;
          root.append(el);
        }
      }
      const { downloadFile } = await import("../../lib/documentFile");
      await downloadFile(root, kind, {
        title: c.title,
        company: "Regia",
        stamp: t("revision") + " " + item.version,
        source: location.href,
      });
    } catch (x) {
      setError(x);
    }
  }
  return (
    <article className="ds-stack ds-card">
      <div className="ds-line">
        <span className="ds-meta">
          {t(item.kind)} · v{item.version} · {day(item.at)} · {item.name}
        </span>
        <span className={c.confirmed ? "ds-pill ds-ok" : "ds-pill"}>
          {t(c.confirmed ? "verifiedContent" : "review")}
        </span>
      </div>
      {item.kind !== "candidate" && <h2>{c.title}</h2>}
      {obsolete && item.kind !== "question" && <small className="ds-warn">{t("compare")}</small>}
      <RecordBody c={c} />
      {!!c.evidence?.length && (
        <div className="ds-flex">
          {c.evidence.map((v) => {
            const [id, n] = v.split(":");
            const s = d.view.sources.find((f) => f.id === id);
            return s ? (
              <small className="ds-pill" key={v}>
                {s.title} · v{n}
              </small>
            ) : null;
          })}
        </div>
      )}
      <div className="ds-flex">
        {d.edit && (!c.confirmed || d.publish) && (
          <button className="btn" onClick={() => edit({ kind: item.kind, entry: item })}>
            {t("revise")}
          </button>
        )}
        {item.version > 1 && (
          <button className="ds-link" aria-expanded={history} onClick={() => show(!history)}>
            {t("history")}
          </button>
        )}
        {(["pdf", "docx"] as const).map((k) => (
          <button type="button" className="ds-link" key={k} onClick={() => void exportDocument(k)}>
            {k.toUpperCase()}
          </button>
        ))}
      </div>
      <ErrorNote error={error} />
      {history && (
        <>
          <ErrorNote error={list.error} />
          {list.data?.records.slice(1).map((v) => (
            <details key={v.version}>
              <summary>
                v{v.version} · {v.name} · {day(v.at)}
              </summary>
              <h3>{v.content.title}</h3>
              <RecordBody c={v.content} />
            </details>
          ))}
        </>
      )}
    </article>
  );
}
