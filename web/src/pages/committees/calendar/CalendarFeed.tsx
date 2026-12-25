// «Nel mio calendario»: l'indirizzo personale da aggiungere a Outlook, Google o Apple. Si legge una volta sola, quando
// lo si crea; poi si può soltanto sostituirlo o spegnerlo.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { bodyCalendarApi } from "../../../api/bodyCalendarApi";
import { CopyBox } from "../../../components/CopyBox";
import { ErrorNote } from "../../../components/ui";
import { fmtDateTime } from "../../../i18n/format";
import { useT } from "../../../i18n/react";

export function CalendarFeed() {
  const t = useT();
  const qc = useQueryClient();
  const feed = useQuery({ queryKey: ["calendar-feed"], queryFn: bodyCalendarApi.feed });
  const [url, setUrl] = useState("");
  const create = useMutation({
    mutationFn: bodyCalendarApi.createFeed,
    onSuccess: (r) => {
      setUrl(r.url);
      qc.invalidateQueries({ queryKey: ["calendar-feed"] });
    },
  });
  const drop = useMutation({
    mutationFn: bodyCalendarApi.dropFeed,
    onSuccess: (r) => {
      setUrl("");
      qc.setQueryData(["calendar-feed"], r);
    },
  });
  const on = feed.data?.active;
  return (
    <div className="flex flex-col gap-3" data-testid="calendario-indirizzo">
      <p className="m-0">{t("bodies.feed.what")}</p>
      {url ? (
        <CopyBox title={t("bodies.feed.yours")} value={url} note={t("bodies.feed.once")} />
      ) : (
        on && (
          <p className="m-0 text-[12.5px] text-muted">
            {t("bodies.feed.active", { date: fmtDateTime(feed.data?.created_at) })}{" "}
            {feed.data?.last_used_at
              ? t("bodies.feed.lastRead", { date: fmtDateTime(feed.data.last_used_at) })
              : t("bodies.feed.neverRead")}
          </p>
        )
      )}
      {(url || on) && (
        <ul className="m-0 flex flex-col gap-1 pl-5 text-[13px]">
          <li>{t("bodies.feed.outlook")}</li>
          <li>{t("bodies.feed.google")}</li>
          <li>{t("bodies.feed.apple")}</li>
        </ul>
      )}
      <p className="m-0 text-[12.5px] text-muted">{t("bodies.feed.reach")}</p>
      <div className="flex flex-wrap gap-2">
        {feed.data && !url && (
          <button
            type="button"
            className={`btn touch-44 ${on ? "" : "btn-primary"}`}
            disabled={create.isPending}
            onClick={() => create.mutate()}
          >
            {t(on ? "bodies.feed.replace" : "bodies.feed.create")}
          </button>
        )}
        {on && (
          <button type="button" className="btn touch-44" disabled={drop.isPending} onClick={() => drop.mutate()}>
            {t("bodies.feed.drop")}
          </button>
        )}
      </div>
      {on && !url && <p className="m-0 text-[12.5px] text-muted">{t("bodies.feed.replaceHelp")}</p>}
      <ErrorNote error={feed.error ?? create.error ?? drop.error} />
    </div>
  );
}
