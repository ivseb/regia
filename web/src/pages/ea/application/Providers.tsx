// I fornitori ICT da cui dipende l'applicazione: chi gestisce i rischi ICT li collega e li toglie da qui.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ElementDetail } from "../../../api";
import { riskApi } from "../../../api/riskApi";
import { RefList } from "../../../components/riskUi";
import { EntitySelect } from "../../../components/select";
import { ErrorNote, SectionTitle } from "../../../components/ui";
import { useT } from "../../../i18n/react";

type App = NonNullable<ElementDetail["application"]>;

/** I fornitori ICT da cui dipende l'applicazione: si collegano e scollegano da qui. */
export function Providers({ app }: { app: App }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["app-providers", app.id],
    queryFn: () => riskApi.applicationProviders(app.id),
    retry: false,
  });
  const [pick, setPick] = useState("");
  const done = () => {
    setPick("");
    qc.invalidateQueries({ queryKey: ["app-providers", app.id] });
    qc.invalidateQueries({ queryKey: ["element"] });
  };
  const link = useMutation({ mutationFn: () => riskApi.linkApp(pick, app.id), onSuccess: done });
  const unlink = useMutation({
    mutationFn: (provider: string) => riskApi.unlinkApp(provider, app.id),
    onSuccess: done,
  });
  if (!q.data) return null; // senza permessi o con il modulo spento il blocco non c'è
  if (q.data.providers.length === 0 && !q.data.can_edit) return null;
  const linked = new Set(q.data.providers.map((p) => p.id));
  return (
    <section
      className="flex flex-col gap-2"
      aria-label={t("application.providers.title")}
      data-testid="fornitori-applicazione"
    >
      <SectionTitle>{t("application.providers.title")}</SectionTitle>
      {q.data.providers.length > 0 && (
        <RefList
          items={q.data.providers}
          empty=""
          onRemove={q.data.can_edit ? (r) => unlink.mutate(r.id) : undefined}
          busy={unlink.isPending}
        />
      )}
      {q.data.can_edit ? (
        <>
          <form
            className="flex flex-wrap gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (pick) link.mutate();
            }}
          >
            <EntitySelect
              kind="supplier"
              className="field max-w-sm"
              aria-label={t("application.providers.pick")}
              required
              noneLabel={t("application.providers.pick")}
              filter={(o) => !linked.has(o.value)}
              value={pick}
              onChange={setPick}
            />
            <button className="btn" disabled={link.isPending || !pick}>
              {t("application.providers.link")}
            </button>
          </form>
          <Link to="/risks" search={{ tab: "providers" }} className="text-[12.5px] text-accent underline">
            {t("application.providers.new")}
          </Link>
        </>
      ) : (
        <p className="m-0 text-[12.5px] text-muted">{t("application.providers.readOnly")}</p>
      )}
      <ErrorNote error={link.error ?? unlink.error} />
    </section>
  );
}
