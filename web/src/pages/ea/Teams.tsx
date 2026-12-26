import { Fragment, lazy, Suspense, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { ErrorNote, Loading, useSingleSubmission } from "../../components/ui";
import { workApi } from "../../api/workApi";
import { tr } from "../../i18n/core";

// Metriche di consegna DORA del team (DevSecOps, fase 5a), caricate solo quando si aprono.
const DoraCard = lazy(() => import("../risk/Dora").then((m) => ({ default: m.DoraCard })));

/** Spazio di delivery del team (work management): la board, oppure il pulsante per crearlo. */
function TeamSpaceCell({ teamId, canWrite }: { teamId: string; canWrite: boolean }) {
  const qc = useQueryClient();
  const spaces = useQuery({ queryKey: ["work", "spaces"], queryFn: workApi.spaces, staleTime: 30_000 });
  const create = useSingleSubmission({
    mutationFn: (key: string) => workApi.createSpace(teamId, key),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["work", "spaces"] }),
  });
  const sp = spaces.data?.items.find((s) => s.team_id === teamId);
  if (sp)
    return (
      <Link
        to="/delivery/board"
        search={{ space: sp.key }}
        className="font-mono text-[12px] text-accent no-underline hover:underline"
      >
        {tr("governance.architecture.board", { key: sp.key })}
      </Link>
    );
  const proposed = spaces.data?.teams_without_space.find((t) => t.id === teamId)?.proposed_key;
  if (!proposed) return null;
  return canWrite ? (
    <span className="flex flex-col gap-0.5">
      <button
        className="btn self-start py-0.5 text-[12.5px]"
        disabled={create.isPending}
        onClick={() => create.mutate(proposed)}
      >
        {tr("governance.architecture.create_the_space", { proposed })}
      </button>
      {create.error && <span className="text-[12px] text-danger">{create.error.message}</span>}
    </span>
  ) : (
    <span className="text-[12px] text-muted">{tr("governance.devsecops.nessuno")}</span>
  );
}

/** Team in Architettura: le applicazioni di ciascuno, la capacità e le metriche di consegna. Si creano e
 *  si gestiscono in un posto solo, Tempo → Team: qui c'è il collegamento. */
export function Teams() {
  const teams = useQuery({ queryKey: ["teams"], queryFn: api.teams });
  const [delivery, setDelivery] = useState<string | null>(null); // team con il riquadro delle metriche aperto
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">{tr("governance.architecture.team_contact_becomes")}</p>
      <p className="m-0 flex max-w-3xl flex-wrap items-center gap-3">
        <span>{tr("governance.architecture.teams_managed_in_real_time")}</span>
        <Link to="/time/team" className="btn no-underline">
          {tr("governance.architecture.manage_teams")}
        </Link>
      </p>
      <ErrorNote error={teams.error} />
      <div className="overflow-x-auto">
        <table className="w-full max-w-3xl border-collapse">
          <thead>
            <tr className="label h-9 text-left">
              <th scope="col" className="border-b-2 border-rule pr-3">
                {tr("governance.requirements.team")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {tr("governance.riskdetail.referente")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3 text-right">
                {tr("governance.architecture.capacity_days_week")}
              </th>
              <th scope="col" className="border-b-2 border-rule pl-3 text-right">
                {tr("governance.compliance.applicazioni")}
              </th>
              <th scope="col" className="border-b-2 border-rule pl-3">
                {tr("governance.architecture.delivery_space")}
              </th>
            </tr>
          </thead>
          <tbody>
            {teams.data?.items.map((t) => (
              <Fragment key={t.id}>
                <tr className="border-b border-hair">
                  <td className="py-2 pr-3 font-medium">
                    {t.name}
                    <button
                      type="button"
                      aria-expanded={delivery === t.id}
                      className="ml-3 bg-transparent p-0 text-[12px] font-normal text-accent underline"
                      onClick={() => setDelivery(delivery === t.id ? null : t.id)}
                    >
                      {tr("governance.architecture.delivery")}
                    </button>
                  </td>
                  <td className="px-3 py-1.5">
                    {t.lead ?? <span className="text-flag">{tr("governance.devsecops.nessuno")}</span>}
                  </td>
                  <td className="px-3 py-1.5 text-right">
                    <span className="font-mono text-[12px]">{t.capacity_days_week ?? 5}</span>
                  </td>
                  <td className="py-2 pl-3 text-right font-mono text-[12px]">{t.applications}</td>
                  <td className="py-1.5 pl-3">
                    <TeamSpaceCell teamId={t.id} canWrite={false} />
                  </td>
                </tr>
                {delivery === t.id && (
                  <tr className="border-b border-hair">
                    <td colSpan={5} className="py-3">
                      <Suspense fallback={<Loading className="m-0 text-muted" />}>
                        <DoraCard scope="team" subject={t.id} />
                      </Suspense>
                    </td>
                  </tr>
                )}
              </Fragment>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
