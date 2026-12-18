import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { api } from "../../api";
import { useMe } from "../../shell";
import { pathOn } from "../../modules";
import { useT } from "../../i18n/react";
import { useStateName } from "../../stateLabels";
import { Pages, usePages } from "../../components/Pages";
import { ErrorNote, Loading, date } from "../../ui";

export function ChangeRegister({ filter = "aperti", text = "" }: { filter?: string; text?: string }) {
  const me = useMe().data;
  const t = useT(),
    stateName = useStateName();
  const nav = useNavigate();
  const [word, setWord] = useState(text);
  const [stack, setStack] = useState<string[]>([]);
  const filters = [
    ["aperti", t("scale.open"), "fase: aperta"],
    ["miei", t("scale.mine"), "autore: me"],
    ["decisioni", t("scale.decide"), ""],
    ["conclusi", t("scale.history"), "fase: chiusa"],
    ["tutti", t("scale.all"), ""],
  ];
  const tab = filters.find(([v]) => v === filter) ?? filters[0];
  const mine = tab[0] === "decisioni";
  const search = text.trim();
  const term = /^CHG-\d+$/i.test(search)
    ? "chiave: " + search.toUpperCase()
    : search
        .replace(/[^\p{L}\p{N}]+/gu, " ")
        .split(/\s+/)
        .filter(Boolean)
        .map((s) => '"' + s + '"')
        .join(" ");
  const query = ["tipo: change", tab[2], term].join(" ").trim();
  const member = me?.active_tenant?.member_id;
  const cursor = stack.at(-1);
  const items = useQuery({
    queryKey: ["change-register", member, query, cursor],
    queryFn: () => api.search(query, cursor, 25, { changes: true }),
    enabled: !mine && !!member,
  });
  const inbox = useQuery({
    queryKey: ["inbox", "change", member],
    queryFn: api.changeInbox,
    enabled: mine && !!member,
  });
  const pending = (inbox.data?.items ?? []).filter(
    (s) =>
      s.element_type === "change" &&
      !s.by_admin &&
      [s.element_key, s.title, s.stage].join(" ").toLowerCase().includes(search.toLowerCase()),
  );
  const view = usePages(pending, search);
  const go = (f: string, q: string) =>
    nav({ to: "/change/calendario", search: { vista: "registro", filtro: f, q: q.trim() || undefined } });
  const rows = items.data;
  return (
    <section className="flex max-w-6xl min-w-0 flex-col gap-3" data-testid="change-register">
      <p className="m-0 text-muted">{tab[0] === "miei" ? t("scale.creatorHint") : t("scale.browse")}</p>
      <div className="flex flex-wrap gap-2">
        {filters.map(([id, label]) => (
          <button
            key={id}
            type="button"
            className="btn touch-44 aria-pressed:bg-sel"
            aria-pressed={tab[0] === id}
            onClick={() => go(id, word)}
          >
            {label}
          </button>
        ))}
      </div>
      <form
        role="search"
        className="flex flex-wrap items-center gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          go(tab[0], word);
        }}
      >
        <input
          type="search"
          maxLength={140}
          className="field max-w-md"
          placeholder={t("scale.query")}
          aria-label={t("scale.query")}
          value={word}
          onChange={(e) => setWord(e.target.value)}
        />
        <button className="btn" type="submit">
          {t("scale.submit")}
        </button>
        {!!text && (
          <button type="button" className="btn" onClick={() => go(tab[0], "")}>
            {t("projects.list.reset")}
          </button>
        )}
      </form>
      <ErrorNote error={mine ? inbox.error : items.error} />
      {(mine ? inbox.isPending : items.isPending) && <Loading />}
      {mine && inbox.data && (
        <>
          {view.controls}
          {!pending.length && <p role="status">{t("scale.emptyQueue")}</p>}
          {view.items.map((s) => (
            <div
              key={s.step_id}
              className="flex min-w-0 flex-wrap items-center justify-between gap-2 border-t border-hair py-2 [overflow-wrap:anywhere]"
            >
              <div className="flex min-w-0 flex-col gap-1">
                <strong>
                  {s.element_key} · {s.title}
                </strong>
                <span className="text-sm text-muted">
                  {s.stage} · {date(s.requested_at)}
                  {s.on_behalf_of && " · " + t("substitutes.decide.onBehalf", { name: s.on_behalf_of })}
                </span>
              </div>
              {s.inline_decision || !pathOn(me, "/change/cab") ? (
                <Link
                  className="touch-44 max-md:inline-flex max-md:items-center"
                  to="/e/$key"
                  params={{ key: s.element_key }}
                  search={{ scheda: "approvazioni" }}
                >
                  {t("scale.read")}
                </Link>
              ) : (
                <Link
                  className="touch-44 max-md:inline-flex max-md:items-center"
                  to="/change/cab/fascicolo/$ref"
                  params={{ ref: s.element_key }}
                >
                  {t("scale.board")}
                </Link>
              )}
            </div>
          ))}
        </>
      )}
      {!mine && rows && (
        <>
          <Pages
            page={stack.length}
            more={!!rows.next}
            busy={items.isFetching}
            change={(p) => setStack(p < stack.length ? stack.slice(0, -1) : [...stack, rows.next!])}
          />
          {!rows.items.length && <p role="status">{t("scale.empty")}</p>}
          {rows.items.map((r) => (
            <Link
              className="grid gap-1 border-t border-hair py-3 no-underline [overflow-wrap:anywhere] md:grid-cols-[8rem_1fr_minmax(9rem,20%)_8rem]"
              key={r.id}
              to="/e/$key"
              params={{ key: r.key }}
            >
              <span className="font-mono text-sm">{r.key}</span>
              <strong>{r.title}</strong>
              {rows.review?.includes(r.id) ? (
                <strong className="text-flag">{t("scale.scope.review")}</strong>
              ) : (
                <span className="text-fg">{stateName(r.state)}</span>
              )}
              <span className="text-sm text-muted">{date(r.updated_at)}</span>
            </Link>
          ))}
        </>
      )}
    </section>
  );
}
