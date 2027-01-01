import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { type EntryView } from "../../api/portalCatalogApi";
import { reportApi, type Portal, type PortalDraft } from "../../api/reportApi";
import { ErrorNote, ago, Loading } from "../../components/ui";
import { portalEntry } from "./PortalForm";
import { useT } from "../../i18n/react";
import { EntryHeader } from "./PortalHeader";
import { Wizard } from "./PortalWizard";

export function PortalNew({ type, draftId }: { type?: string; draftId?: string }) {
  const t = useT();
  const portal = useQuery({ queryKey: ["portal"], queryFn: reportApi.portal });
  const [opened, setOpened] = useState<string>();
  if (portal.error)
    return (
      <div className="p-6">
        <ErrorNote error={portal.error} />
      </div>
    );
  // Una bozza appena nata altrove può mancare dall'elenco in memoria: si aspetta quello nuovo, invece di aprire un
  // modulo vuoto. Una volta aperto, il modulo non si smonta più per un aggiornamento dell'elenco.
  const late =
    !!draftId && opened !== draftId && portal.isFetching && !portal.data?.drafts.some((d) => d.id === draftId);
  if (!portal.data || late) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  if (draftId && opened !== draftId) setOpened(draftId);
  const asked = portal.data.drafts.find((d) => d.id === draftId);
  const found = portal.data.entries.find((x) => x.key === (asked?.entry ?? type)) ?? portal.data.entries[0];
  if (!found) return <p className="px-4 py-6 text-muted md:px-7">{t("work.portal.noTypesAvailable")}</p>;
  // La chiave viene dall'indirizzo, non dai dati: il primo salvataggio crea la bozza e ricarica il portale, e il
  // modulo non deve ripartire da capo (riportando indietro chi è già andato avanti, o svuotandosi).
  return <PortalStart key={draftId ?? found.key} entry={found} portal={portal.data} draftId={draftId} asked={asked} />;
}

/**
 * Con una bozza aperta della stessa voce si chiede prima se riprenderla o iniziarne una nuova: «Nuova richiesta» non
 * deve riaprire (e far sovrascrivere) un bisogno diverso. La domanda si decide all'arrivo sulla voce: la bozza nuova,
 * appena salvata dal modulo, non la fa ricomparire.
 */
function PortalStart({
  entry: found,
  portal,
  draftId,
  asked,
}: {
  entry: EntryView;
  portal: Portal;
  draftId?: string;
  asked?: PortalDraft;
}) {
  // L'elenco iniziale può essere già superato (invio o eliminazione in un'altra
  // scheda). Una bozza nata durante la compilazione non deve mai smontare il modulo.
  const [initial, setInitial] = useState(
    () => new Set(draftId ? [] : portal.drafts.filter((d) => d.entry === found.key).map((d) => d.id)),
  );
  // Nel portale non si chiedono i campi obbligatori solo per le fasi interne (es. il piano di rilascio).
  const entry = portalEntry(found);
  const open = portal.drafts.filter((d) => d.entry === entry.key && initial.has(d.id));
  if (open.length > 0) return <ResumeOrNew entry={entry} drafts={open} onNew={() => setInitial(new Set())} />;
  return <Wizard entry={entry} portal={portal} draft={asked} />;
}

/** «Riprendi «…»» oppure «Inizia una richiesta nuova»: la bozza aperta resta com'è finché non la si riprende. */
function ResumeOrNew({ entry, drafts, onNew }: { entry: EntryView; drafts: PortalDraft[]; onNew: () => void }) {
  const t = useT();
  return (
    <>
      <EntryHeader entry={entry} />
      <section
        className="flex max-w-3xl flex-col gap-4 px-4 pb-12 md:px-7"
        aria-label={t("portal.progress.chooseTitle", { count: drafts.length })}
        data-testid="riprendi-o-nuova"
      >
        <h2 className="m-0 text-[20px] font-bold">{t("portal.progress.chooseTitle", { count: drafts.length })}</h2>
        <p className="m-0 max-w-2xl text-muted">{t("portal.progress.chooseIntro")}</p>
        <ul className="m-0 flex list-none flex-col p-0">
          {drafts.map((d) => (
            <li key={d.id} className="flex flex-wrap items-center gap-3 border-b border-hair py-2.5">
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="min-w-0 font-semibold break-words">{d.title || t("work.portal.untitled")}</span>
                <span className="text-[12px] text-muted">{t("work.portal.saved", { when: ago(d.updated_at) })}</span>
              </span>
              {/* Il titolo è già accanto: sul pulsante basta «Riprendi», che sul telefono non esce dallo schermo. */}
              <Link
                to="/portal/new"
                search={{ kind: d.entry, draft: d.id }}
                aria-label={t("portal.progress.resumeNamed", { title: d.title || t("work.portal.untitled") })}
                className="btn no-underline"
              >
                {t("portal.progress.resume")}
              </Link>
            </li>
          ))}
        </ul>
        <button type="button" className="btn btn-primary self-start" onClick={onNew}>
          {t("portal.progress.startNew")}
        </button>
        <Link to="/portal" className="touch-44 self-start text-[12px] text-muted underline">
          {t("work.portal.backToPortal")}
        </Link>
      </section>
    </>
  );
}
