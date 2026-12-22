// «È lo stesso prodotto di un'altra applicazione?»: riunisce in questa le altre applicazioni di terze parti
// che sono copie dello stesso software (internal/modules/devsecops/deploy/products.go). Prima della conferma il
// server dice quali servizi passano e quali dichiarazioni «non ci riguarda» cambiano portata.
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type Application } from "../../api";
import { dsoApi } from "../../api/devsecopsApi";
import { tr } from "../../i18n/core";
import { OptionSelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";

export function GatherProduct({ refKey, title }: { refKey: string; title: string }) {
  const [open, setOpen] = useState(false);
  if (!open) {
    return (
      <button type="button" className="btn self-start py-1.5" onClick={() => setOpen(true)}>
        {tr("application.prodotto.open")}
      </button>
    );
  }
  return <Merge refKey={refKey} title={title} onClose={() => setOpen(false)} />;
}

function Merge({ refKey, title, onClose }: { refKey: string; title: string; onClose: () => void }) {
  const qc = useQueryClient();
  const [choices, setChoices] = useState<string[]>([]);
  const apps = useQuery({ queryKey: ["applications", "da-riunire"], queryFn: () => api.applications() });
  const options = (apps.data?.items ?? [])
    .filter((a) => a.origin === "third_party" && !a.joined_into && a.key !== refKey && a.id !== refKey)
    .map((a) => ({ value: a.id, label: a.name, detail: a.code || a.key }));
  const prev = useQuery({
    queryKey: ["dso-join", refKey, choices],
    queryFn: () => dsoApi.join(refKey, choices, true),
    enabled: choices.length > 0,
    gcTime: 0,
  });
  const join = useMutation({
    mutationFn: () => dsoApi.join(refKey, choices, false),
    onSuccess: async () => {
      await qc.invalidateQueries();
      onClose();
    },
  });
  const p = choices.length > 0 ? prev.data : undefined;
  return (
    <form
      className="flex min-w-0 flex-col gap-3 border border-hair p-3"
      data-testid="riunisci"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        join.mutate();
      }}
    >
      <p className="m-0 max-w-2xl text-[13px] text-muted">{tr("application.prodotto.spiega", { title })}</p>
      {apps.data && options.length === 0 ? (
        <p className="m-0">{tr("application.prodotto.nessuna")}</p>
      ) : (
        <label className="flex min-w-0 max-w-xl flex-col gap-1">
          <span className="label">{tr("application.prodotto.choose")}</span>
          <OptionSelect
            multiple
            options={options}
            value={choices}
            onChange={setChoices}
            placeholder={tr("application.prodotto.cerca")}
            aria-label={tr("application.prodotto.choose")}
          />
        </label>
      )}
      {p && (
        <div className="flex flex-col gap-1 text-[13px]" data-testid="riunisci-anteprima">
          <ul className="m-0 flex list-none flex-col p-0">
            {p.applications.map((a) => (
              <li key={a.key} className="border-b border-hair py-1">
                <span className="font-semibold">{a.title}</span>{" "}
                <span className="text-muted">
                  {a.services.length
                    ? tr("application.prodotto.passano", { count: a.services.length, elenco: a.services.join(", ") })
                    : tr("application.prodotto.no_services")}
                </span>
              </li>
            ))}
          </ul>
          {p.statements_lost > 0 && (
            <p className="m-0 max-w-2xl font-semibold text-flag">
              {tr("application.prodotto.vex_perse", { count: p.statements_lost })}
            </p>
          )}
          {p.statements_gained > 0 && (
            <p className="m-0 max-w-2xl font-semibold text-flag">
              {tr("application.prodotto.extended_vex", { count: p.statements_gained, title })}
            </p>
          )}
          <p className="m-0 max-w-2xl text-muted">{tr("application.prodotto.withdrawn_many")}</p>
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={!p || prev.isFetching || join.isPending}>
          {tr("application.prodotto.conferma", { title })}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {tr("application.prodotto.annulla")}
        </button>
      </div>
      <ErrorNote error={apps.error ?? (choices.length > 0 ? prev.error : null) ?? join.error} />
    </form>
  );
}

/** Nella pagina di un'applicazione riunita in un'altra: dice dov'è finita. */
export function MergedInto({ app }: { app: Application }) {
  if (!app.joined_into) return null;
  return (
    <p className="m-0 max-w-2xl border-l-2 border-flag pl-3" data-testid="riunita-in">
      {tr("application.prodotto.convened_in")}{" "}
      <Link to="/e/$key" params={{ key: app.joined_into }} className="font-semibold">
        {app.joined_into_title}
      </Link>
      . <span className="text-muted">{tr("application.prodotto.convened_explain")}</span>
    </p>
  );
}
