// «Le mie revisioni»: le voci che le campagne aperte chiedono a me di confermare o revocare, da
// tutte le campagne insieme. Non serve un permesso: vede solo le voci assegnate.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading } from "../../ui";
import { useT } from "../../i18n/react";
import { accessApi } from "../../accessApi";
import { ItemRow } from "./CampaignPage";

export function MyReviewsPage() {
  const t = useT();
  const qc = useQueryClient();
  const mine = useQuery({ queryKey: ["access", "mine"], queryFn: accessApi.mine });
  const decide = useMutation({
    mutationFn: (v: { n: number; id: string; d: "keep" | "revoke"; note: string }) =>
      accessApi.decide(v.n, [v.id], v.d, v.note),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["access"] }),
  });
  const items = mine.data?.items ?? [];
  const pending = items.filter((i) => i.decision === "pending").length;
  return (
    <>
      <PageHeader
        path={t("accessi.mineView.path")}
        title={t("accessi.mineView.title")}
        aiuto={t("accessi.mineView.intro")}
      />
      <div className="flex max-w-[1000px] flex-col gap-4 px-4 py-4 md:px-7">
        {mine.isPending && <Loading />}
        <ErrorNote error={mine.error ?? decide.error} />
        {mine.data && items.length === 0 && <p className="m-0">{t("accessi.mineView.empty")}</p>}
        {pending > 0 && <p className="m-0 font-semibold">{t("accessi.mineView.count", { count: pending })}</p>}
        <ul className="m-0 flex list-none flex-col p-0">
          {items.map((it) => (
            <ItemRow
              key={it.id}
              it={it}
              showCampaign
              pending={decide.isPending}
              onDecide={(d, note) => decide.mutate({ n: it.campaign_number, id: it.id, d, note })}
            />
          ))}
        </ul>
      </div>
    </>
  );
}
