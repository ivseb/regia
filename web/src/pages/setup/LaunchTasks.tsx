import { lazy } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { call } from "../../http";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { setupApi, type LaunchTask } from "../../api/setupApi";
import { ownersApi } from "../../api/ownersApi";
import { objectLink, ownerText } from "../../components/OwnersUi";
import { GuidedTool } from "./LaunchPeople";

const Owners = lazy(() => import("../configuration/OwnersConfig").then((m) => ({ default: m.OwnersTab })));
type State = LaunchTask["state"];
const path = "/setup/assignments";
export function useLaunchTasks(enabled: boolean) {
  const active = useMe().data?.active_tenant;
  return useQuery({
    queryKey: ["avvio", "incarichi", active?.tenant_id, active?.member_id],
    enabled,
    queryFn: setupApi.tasks,
    retry: false,
  });
}

export function LaunchTasks({ admin = false }: { admin?: boolean }) {
  const t = useT(),
    qc = useQueryClient();
  const tasks = useLaunchTasks(true);
  const all = useQuery({ queryKey: ["config-owners", "all"], queryFn: () => ownersApi.owners(), enabled: admin });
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
      <h2 className="text-xl font-semibold">{t(admin ? "setupGuide.delegates" : "setupGuide.myTasks")}</h2>
      <p>{t(admin ? "setupGuide.tasksIntro" : "setupGuide.reviewHelp")}</p>
      {admin && (
        <GuidedTool title={t("setupGuide.manageOwners")} hint={t("setupGuide.tasksHelp")}>
          <Owners />
        </GuidedTool>
      )}
      <ErrorNote error={change.error ?? all.error} />
      {admin && all.isPending ? <Loading /> : admin && !rows.length && <p>{t("setupGuide.tasksEmpty")}</p>}
      {rows.map(({ id, area, kind, key, target, who, task }) => {
        const link = objectLink(area, kind, key);
        const send = (state: State | "cancel") => change.mutate({ owner: id, revision: task?.revision ?? 0, state });
        return (
          <div key={id} className="grid gap-2 border-b border-hair py-3">
            <strong>
              {t(`owners.area.${area}`)} {target && " · " + target} {who && " · " + who}
            </strong>
            {!admin && <p className="text-muted">{t(`owners.area.${area}.d`)}</p>}
            <div className="flex flex-wrap items-center gap-2">
              {task && (
                <span className={task.state === "done" ? "text-ok" : "text-flag"}>{t(`setupGuide.${task.state}`)}</span>
              )}
              <Link className="btn" to={link.to as never} params={link.params as never}>
                {t("setupGuide.configure")}
              </Link>
              {admin && !task && (
                <button className="btn" disabled={busy} onClick={() => send("open")}>
                  {t("setupGuide.request")}
                </button>
              )}
              {admin && task && task.state !== "done" && (
                <button className="btn" disabled={busy} onClick={() => send("done")}>
                  {t("setupGuide.approve")}
                </button>
              )}
              {admin && task && task.state !== "open" && (
                <button className="btn" disabled={busy} onClick={() => send("open")}>
                  {t("setupGuide.reopen")}
                </button>
              )}
              {admin && task && (
                <button className="btn btn-quiet" disabled={busy} onClick={() => send("cancel")}>
                  {t("setupGuide.cancel")}
                </button>
              )}
              {!admin && task?.state === "open" && (
                <button className="btn btn-primary" disabled={busy} onClick={() => send("review")}>
                  {t("setupGuide.submit")}
                </button>
              )}
            </div>
          </div>
        );
      })}
    </section>
  );
}
