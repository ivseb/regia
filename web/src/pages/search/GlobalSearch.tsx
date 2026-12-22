import { useState, useEffect } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, orgApi } from "../../api";
import { searchEntities } from "../../components/entities";
import { paletteQuery, useRelatedResults, useSearchTypes } from "../../globalSearch";
import { useT } from "../../i18n/react";
import { useTypeNames } from "../../api/typesApi";
import { ErrorNote, Loading, ago } from "../../components/ui";
import { PageHeader } from "../../shell";
import { Select } from "../../components/select";
import { pathVisible } from "../../modules";

function Excerpt({ text, term }: { text: string; term: string }) {
  const clean = text.replace(/\s+/g, " ").trim();
  const part = term.split(/\s+/).pop() || term;
  const i = clean.toLocaleLowerCase().indexOf(part.toLocaleLowerCase());
  const start = Math.max(0, i - 68);
  return (
    <p className="m-0 line-clamp-3 text-sm text-muted">
      {start > 0 && "…"}
      {i < 0 ? (
        clean.slice(0, 200)
      ) : (
        <>
          {clean.slice(start, i)}
          <mark>{clean.slice(i, i + part.length)}</mark>
          {clean.slice(i + part.length, start + 200)}
        </>
      )}
      {clean.length > start + 200 && "…"}
    </p>
  );
}

export function GlobalSearch({ q = "", tipo = "" }: { q?: string; tipo?: string }) {
  const t = useT();
  const tn = useTypeNames();
  const navigate = useNavigate();
  const me = useQuery({ queryKey: ["me"], queryFn: api.me }).data;
  const types = useSearchTypes(me);
  const related = useRelatedResults(me, q, tipo);
  const directory = !!me && pathVisible(me, "/requests");
  const people = useQuery({
    queryKey: ["global-people", me?.active_tenant?.member_id, q],
    queryFn: () => searchEntities("member", q, { limit: 30 }),
    enabled: directory && q.length >= 2 && (!tipo || tipo === "people"),
    retry: false,
    staleTime: 15_000,
  });
  const units = useQuery({
    queryKey: ["global-units", me?.active_tenant?.member_id, q],
    queryFn: () => orgApi.units({ q, limit: 30 }),
    enabled: directory && q.length >= 2 && (!tipo || tipo === "units"),
    retry: false,
    staleTime: 15_000,
  });
  const members = people.isEnabled ? (people.data ?? []) : [];
  const teams = units.isEnabled ? (units.data?.items ?? []) : [];
  const [text, setText] = useState(q);
  useEffect(() => setText(q), [q]);
  const run = (term: string, scope: string) =>
    navigate({ to: "/search", search: { q: term.trim(), kind: scope || undefined } });
  const query = paletteQuery(q, tipo ? types.filter((k) => k === tipo) : types);
  const search = useInfiniteQuery({
    queryKey: ["search", "global", me?.active_tenant?.member_id, query],
    queryFn: ({ pageParam }) => api.search(query!, pageParam, 24, { documents: true }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (p) => p.next || undefined,
    enabled: !!query && q.length >= 2 && !!me,
    retry: false,
  });
  const busy = related.loading || search.isFetching || people.isFetching || units.isFetching;
  const results = search.data?.pages ?? [];
  const empty =
    !results.some((p) => p.items.length) &&
    !related.groups.length &&
    !related.cycles.length &&
    !members.length &&
    !teams.length;
  const row = "flex flex-col gap-1 border-b border-hair py-4 [overflow-wrap:anywhere]";
  const title = "text-base font-semibold no-underline hover:underline";
  return (
    <>
      <PageHeader path={t("palette.global")} title={t("palette.resultsTitle")} />
      <div className="w-full max-w-5xl px-4 pb-10 md:px-7">
        <form
          className="mb-2 flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            run(text, tipo);
          }}
        >
          <label className="flex min-w-0 flex-[2_1_18rem] flex-col gap-1">
            <span className="label">
              {t("palette.context", {
                name: me?.tenants.find((o) => o.tenant_id === me.active_tenant?.tenant_id)?.name ?? "",
              })}
            </span>
            <input
              type="search"
              className="field"
              minLength={2}
              required
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </label>
          <label className="flex min-w-0 flex-[1_1_12rem] flex-col gap-1">
            <span className="label">{t("palette.scope")}</span>
            <Select value={tipo} onChange={(e) => run(text, e.target.value)}>
              <option value="">{t("palette.all")}</option>
              {directory && <option value="people">{t("keyboard.group.people")}</option>}
              {directory && <option value="units">{t("keyboard.group.units")}</option>}
              {types
                .filter((k) => tn.byKey.has(k))
                .map((k) => (
                  <option key={k} value={k}>
                    {tn.plural(k)}
                  </option>
                ))}
              {pathVisible(me, "/test/cycles") && <option value="cycles">{t("palette.group.cycles")}</option>}
              {pathVisible(me, "/releases") && <option value="releases">{t("palette.group.releases")}</option>}
            </Select>
          </label>
          <button className="btn btn-primary">{t("palette.submit")}</button>
        </form>
        {tipo && (
          <button className="btn" onClick={() => run(text, "")}>
            {t("palette.reset")}
          </button>
        )}
        <ErrorNote error={search.error} />
        {(related.error || (people.isEnabled && people.error) || (units.isEnabled && units.error)) && (
          <p role="status">{t("palette.partial")}</p>
        )}
        <div aria-live="polite">
          {q.length < 2 ? <p>{t("palette.min")}</p> : empty && !busy && !search.error && <p>{t("palette.noHits")}</p>}
          {busy && <Loading />}
        </div>
        {results.flatMap((p) =>
          p.items.map((el) => {
            const doc = p.documents?.[el.id];
            const stamp =
              doc &&
              [
                doc.approved && t("palette.approved", { n: doc.approved }),
                doc.current !== doc.approved &&
                  t(doc.controlled ? "palette.working" : "palette.shared", { n: doc.current }),
              ]
                .filter(Boolean)
                .join(" · ");
            return (
              <article className={row} key={el.id}>
                <div className="flex flex-wrap gap-x-2 text-xs text-muted">
                  <b className="font-mono">{el.key}</b>
                  <span>{tn.name(el.type, el.type_name)}</span>
                  <span>{stamp || el.state}</span>
                  <span>{ago(el.updated_at)}</span>
                  {el.type === "change" && pathVisible(me, "/releases") && (
                    <Link to="/change/$number/certification" params={{ number: el.key }}>
                      {t("palette.cert")}
                    </Link>
                  )}
                </div>
                <Link
                  className={title}
                  to={el.type === "page" ? "/documents/$key" : "/e/$key"}
                  params={{ key: el.key }}
                >
                  {el.title}
                </Link>
                {el.body_text && <Excerpt text={el.body_text} term={q} />}
              </article>
            );
          }),
        )}
        {search.hasNextPage && (
          <button className="btn mt-3" disabled={search.isFetchingNextPage} onClick={() => search.fetchNextPage()}>
            {t("palette.more")}
          </button>
        )}
        {related.cycles.map((c) => (
          <article key={c.id} className={row}>
            <span className="text-xs text-muted">
              {[t("palette.group.cycles"), c.version, c.environment, c.change_number].filter(Boolean).join(" · ")}
            </span>
            <Link className={title} to="/test/cycles/$id" params={{ id: c.id }}>
              {c.name}
            </Link>
          </article>
        ))}
        {related.groups.map((g) => (
          <article key={g.key} className={row}>
            <span className="text-xs text-muted">
              {[t("palette.group.releases"), g.change, ...g.components.map((c) => c.to)].filter(Boolean).join(" · ")}
            </span>
            <Link className={title} to="/releases" search={{ release: g.key }}>
              {g.title || g.change || g.key}
            </Link>
          </article>
        ))}
        {members.map((m) => (
          <article key={m.value} className={row}>
            <span className="text-xs text-muted">
              {[t("keyboard.group.people"), m.detail].filter(Boolean).join(" · ")}
            </span>
            <Link className={title} to="/requests" search={{ q: `assegnatario: "${m.label.replace(/"/g, "")}"` }}>
              {m.label} · {t("palette.assigned")}
            </Link>
          </article>
        ))}
        {teams.map((u) => (
          <article key={u.id} className={row}>
            <span className="text-xs text-muted">{t("keyboard.group.units")}</span>
            <Link
              className={title}
              to="/requests"
              search={{ q: `tipo: business_request unita: "${u.name.replace(/"/g, "")}"` }}
            >
              {u.name} · {t("palette.requests")}
            </Link>
          </article>
        ))}
      </div>
    </>
  );
}
