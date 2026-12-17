import { lazy } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { call } from "../http";
import { useT } from "../i18n/react";
import { useMe } from "../shell";
import { ErrorNote, Loading } from "../ui";
import { avvioApi, type LaunchTask } from "../avvioApi";
import { responsabiliApi } from "../responsabiliApi";
import { objectLink, ownerText } from "./ResponsabiliUi";
import { GuidedTool } from "./LaunchPeople";

const Owners = lazy(() => import("./ResponsabiliConfig").then((m) => ({ default: m.ResponsabiliTab })));
type State = LaunchTask["state"];
const path = "/avvio/incarichi";
export function useLaunchTasks(enabled: boolean) {
  const active = useMe().data?.active_tenant;
  return useQuery({
    queryKey: ["avvio", "incarichi", active?.tenant_id, active?.member_id],
    enabled,
    queryFn: avvioApi.tasks,
    retry: false,
  });
}

export function LaunchTasks({ admin = false }: { admin?: boolean }) {
  const t = useT(),
    qc = useQueryClient();
  const tasks = useLaunchTasks(true);
  const all = useQuery({ queryKey: ["config-owners", "all"], queryFn: () => responsabiliApi.owners(), enabled: admin });
  const change = useMutation({
    mutationFn: (input: { owner: string; state: State | "cancel"; revision: number }) => call("POST", path, input),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["avvio"] }),
  });
  if (tasks.error) return <ErrorNote error={tasks.error} />;
  const list = tasks.data?.items ?? [];
  if (!admin && !list.length) return null;
  const rows = admin
    ? (all.data?.items ?? [])
        .filter((o) => !o.implicit)
        .map((o) => ({
          id: o.id,
          who: ownerText(t, o),
          area: o.area,
          kind: o.kind,
          key: o.key,
          target: o.object_name,
          task: list.find((i) => i.owner === o.id),
        }))
    : list.map((task) => ({
        id: task.owner,
        who: "",
        area: task.area,
        kind: task.kind,
        key: task.key,
        target: task.key,
        task,
      }));
  const busy = change.isPending || tasks.isFetching;
  return (
    <section className="grid min-w-0 gap-3">
      <h2 className="text-xl font-semibold">{t(admin ? "guidaAvvio.delegates" : "guidaAvvio.myTasks")}</h2>
      <p>{t(admin ? "guidaAvvio.tasksIntro" : "guidaAvvio.reviewHelp")}</p>
      {admin && (
        <GuidedTool title={t("guidaAvvio.manageOwners")} hint={t("guidaAvvio.tasksHelp")}>
          <Owners />
        </GuidedTool>
      )}
      <ErrorNote error={change.error ?? all.error} />
      {admin && all.isPending ? <Loading /> : admin && !rows.length && <p>{t("guidaAvvio.tasksEmpty")}</p>}
      {rows.map(({ id, area, kind, key, target, who, task }) => {
        const link = objectLink(area, kind, key);
        const send = (state: State | "cancel") => change.mutate({ owner: id, revision: task?.revision ?? 0, state });
        return (
          <div key={id} className="grid gap-2 border-b border-hair py-3">
            <strong>
              {t(`responsabili.area.${area}`)} {target && " · " + target} {who && " · " + who}
            </strong>
            {!admin && <p className="text-muted">{t(`responsabili.area.${area}.d`)}</p>}
            <div className="flex flex-wrap items-center gap-2">
              {task && (
                <span className={task.state === "done" ? "text-ok" : "text-flag"}>{t(`guidaAvvio.${task.state}`)}</span>
              )}
              <Link className="btn" to={link.to as never} params={link.params as never}>
                {t("guidaAvvio.configure")}
              </Link>
              {admin && !task && (
                <button className="btn" disabled={busy} onClick={() => send("open")}>
                  {t("guidaAvvio.request")}
                </button>
              )}
              {admin && task && task.state !== "done" && (
                <button className="btn" disabled={busy} onClick={() => send("done")}>
                  {t("guidaAvvio.approve")}
                </button>
              )}
              {admin && task && task.state !== "open" && (
                <button className="btn" disabled={busy} onClick={() => send("open")}>
                  {t("guidaAvvio.reopen")}
                </button>
              )}
              {admin && task && (
                <button className="btn btn-quiet" disabled={busy} onClick={() => send("cancel")}>
                  {t("guidaAvvio.cancel")}
                </button>
              )}
              {!admin && task?.state === "open" && (
                <button className="btn btn-primary" disabled={busy} onClick={() => send("review")}>
                  {t("guidaAvvio.submit")}
                </button>
              )}
            </div>
          </div>
        );
      })}
    </section>
  );
}
