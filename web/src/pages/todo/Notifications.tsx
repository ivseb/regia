import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { collab, type Notification } from "../../api";
import { todoApi } from "../../api/todoApi";
import { PageHeader } from "../../shell";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { fmtDate } from "../../i18n/format";
import { NOTIFICATIONS_ID } from "../auth/notificationKinds";
import { GroupRow } from "./notifications/GroupRow";
import { InTodo, useInTodo } from "./notifications/NotificationRow";
import { usePortalOnly } from "./notifications/NotificationText";
import { type Group, groupByElement } from "./notifications/groups";

export { Describe } from "./notifications/Describe";

// I gruppi seguono la mezzanotte locale, anche nei giorni in cui cambia l'ora.
function dayLabel(iso: string): string {
  const d = new Date(iso);
  const today = new Date();
  const start = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const diff = Math.round((start(today) - start(d)) / 86_400_000);
  if (diff === 0) return tr("work.notifications.today");
  if (diff === 1) return tr("work.notifications.yesterday");
  return fmtDate(d, {
    weekday: "long",
    day: "numeric",
    month: "long",
    year: d.getFullYear() === today.getFullYear() ? undefined : "numeric",
  });
}

/** Contatore delle notifiche non lette (campanella del guscio). */
export function useUnread(enabled: boolean) {
  return useQuery({ queryKey: ["notifications", "count"], queryFn: collab.unread, enabled, refetchInterval: 120_000 });
}

// Notifiche in-app: elenco per giorno, lettura, silenzio per elemento. Le preferenze stanno nel profilo.
export function Notifications() {
  const t = useT();
  const qc = useQueryClient();
  const unreadOnly = !!(useSearch({ strict: false }) as { unread?: boolean }).unread;
  const navigate = useNavigate();
  const portal = usePortalOnly();
  const list = useInfiniteQuery({
    queryKey: ["notifications", "list", unreadOnly],
    queryFn: ({ pageParam }) => collab.notifications(unreadOnly, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next,
  });
  const count = useUnread(true);
  const refresh = () => qc.invalidateQueries({ queryKey: ["notifications"] });
  const read = useMutation({ mutationFn: (id: string) => collab.markRead(id), onSuccess: refresh });
  const readAll = useMutation({ mutationFn: collab.markAllRead, onSuccess: refresh });
  const silenced = useQuery({ queryKey: ["notifications", "silenced"], queryFn: todoApi.silenced });
  const silence = useMutation({
    mutationFn: ({ g, on }: { g: Group; on: boolean }) => todoApi.silence(g.key, on),
    onSuccess: () => {
      refresh();
      qc.invalidateQueries({ queryKey: ["todo"] });
    },
  });
  const inTodo = useInTodo(!portal);
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const silencedIds = new Set(silenced.data?.items ?? []);

  const groups: { day: string; groups: Group[] }[] = [];
  const perDay: { day: string; items: Notification[] }[] = [];
  for (const n of items) {
    const day = dayLabel(n.created_at);
    if (perDay.at(-1)?.day !== day) perDay.push({ day, items: [] });
    perDay.at(-1)!.items.push(n);
  }
  for (const d of perDay) groups.push({ day: d.day, groups: groupByElement(d.items, portal) });

  return (
    <InTodo.Provider value={inTodo}>
      <PageHeader
        aiuto={portal ? t("notifications.messages.portalIntro") : t("notifications.activity.intro")}
        path={portal ? t("shell.portal.name") : t("todo.act.path")}
        title={portal ? t("notifications.messages.portalTitle") : t("todo.nav.activity")}
        actions={
          <>
            <Link to="/profile" hash={NOTIFICATIONS_ID} className="btn no-underline">
              {t("work.notifications.prefs")}
            </Link>
            {/* Chi ha solo il portale non ha «Da fare»: torna alle sue richieste. */}
            {portal ? (
              <Link to="/portal" className="btn no-underline">
                {t("notifications.messages.portalBack")}
              </Link>
            ) : (
              <Link to="/todo" className="btn no-underline">
                {t("todo.act.todo")}
              </Link>
            )}
            <button
              className="btn"
              disabled={readAll.isPending || !count.data?.unread}
              onClick={() => readAll.mutate()}
            >
              {t("work.notifications.markAll")}
            </button>
          </>
        }
      />
      <div
        role="tablist"
        aria-label={t("work.notifications.filter")}
        className="flex gap-6 border-b border-hair px-4 pt-1 md:px-7"
      >
        {[false, true].map((u) => (
          <button
            key={String(u)}
            role="tab"
            aria-selected={unreadOnly === u}
            className={`pb-2.5 ${unreadOnly === u ? "border-b-2 border-fg font-semibold" : "text-muted hover:text-fg"}`}
            onClick={() =>
              void navigate({
                to: "/notifications",
                search: { unread: u || undefined },
                replace: true,
                resetScroll: false,
              })
            }
          >
            {u ? t("work.notifications.tabUnread") : t("work.notifications.tabAll")}
            {u && !!count.data?.unread && (
              <span className="ml-1.5 font-mono text-[11.5px] tabular">
                {count.data.unread >= 100 ? "99+" : count.data.unread}
              </span>
            )}
          </button>
        ))}
      </div>
      <ErrorNote error={list.error ?? readAll.error ?? silence.error} />
      {groups.map((g) => (
        <section key={g.day} aria-label={g.day}>
          <h2 className="label m-0 border-b-2 border-rule px-4 pt-5 pb-1.5 first-letter:uppercase md:px-7">{g.day}</h2>
          <ol className="m-0 list-none p-0">
            {g.groups.map((x) => (
              <GroupRow
                key={x.id}
                g={x}
                silenced={!!x.elementId && silencedIds.has(x.elementId)}
                onOpen={(n) => !n.read_at && read.mutate(n.id)}
                onSilence={(grp, on) => silence.mutate({ g: grp, on })}
              />
            ))}
          </ol>
        </section>
      ))}
      {list.data && items.length === 0 && (
        <p className="px-4 py-8 text-muted md:px-7">
          {unreadOnly ? t("work.notifications.emptyUnread") : t("work.notifications.empty")}
        </p>
      )}
      {list.hasNextPage && (
        <div className="px-4 md:px-7">
          <button className="btn my-4" onClick={() => list.fetchNextPage()} disabled={list.isFetchingNextPage}>
            {list.isFetchingNextPage ? t("work.notifications.loading") : t("work.notifications.more")}
          </button>
        </div>
      )}
    </InTodo.Provider>
  );
}
