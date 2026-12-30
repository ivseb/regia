import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { reportApi } from "../../api/reportApi";
import type { EntryView } from "../../api/portalCatalogApi";
import { useProposedSponsor } from "../../components/sponsor";
import { useT } from "../../i18n/react";
import { Field, type Form } from "./PortalForm";

/**
 * Lo sponsor nel modulo. Se la voce lo chiede al richiedente, si cerca per nome e si
 * sceglie (facoltativo: senza, lo indica il demand manager); altrimenti una riga dice chi lo indicherà.
 */
export function SponsorField({ entry, f, setF }: { entry: EntryView; f: Form; setF: (f: Form) => void }) {
  const t = useT();
  const [text, setText] = useState("");
  const [typed, setTyped] = useState("");
  useEffect(() => {
    const id = window.setTimeout(() => setTyped(text.trim()), 300);
    return () => window.clearTimeout(id);
  }, [text]);
  const found = useQuery({
    queryKey: ["portal", "people", typed],
    queryFn: () => reportApi.portalPeople(typed),
    enabled: entry.sponsor === "requester" && typed.length >= 2,
  });
  const asked = entry.sponsor === "requester" && !f.sponsor_id;
  const usual = useProposedSponsor(asked ? f.requesting_unit_id : undefined);
  if (entry.sponsor !== "requester") {
    return entry.sponsor_text ? (
      <p className="m-0 border-l-2 border-hair pl-3 text-[13px] text-muted">{entry.sponsor_text}</p>
    ) : null;
  }
  if (f.sponsor_id) {
    return (
      <div className="flex flex-col gap-1.5" role="group" aria-label={t("portal.return.sponsor")}>
        <span className="label">{t("portal.return.sponsor")}</span>
        <span className="flex flex-wrap items-center gap-2">
          <span className="font-semibold">{f.sponsor_name || t("portal.return.sponsorChosen")}</span>
          <button type="button" className="btn py-1" onClick={() => setF({ ...f, sponsor_id: "", sponsor_name: "" })}>
            {t("portal.return.sponsorChange")}
          </button>
        </span>
        <span className="text-[12.5px] text-muted">{t("portal.return.sponsorHint")}</span>
      </div>
    );
  }
  const items = typed.length >= 2 ? (found.data?.items ?? []) : [];
  return (
    <div className="flex flex-col gap-1.5">
      <Field label={t("portal.return.sponsor")} hint={t("portal.return.sponsorHint")}>
        <input
          type="search"
          className="field max-w-md"
          placeholder={t("portal.return.sponsorSearch")}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      </Field>
      {usual && !typed && (
        <p className="m-0 flex flex-wrap items-center gap-2 text-[13px]" data-testid="sponsor-usual">
          {t("sponsorProposal.usually", { name: usual.name, unit: usual.unit })}
          <button
            type="button"
            className="btn py-1"
            onClick={() => setF({ ...f, sponsor_id: usual.member_id, sponsor_name: usual.name })}
          >
            {t("sponsorProposal.use", { name: usual.name })}
          </button>
        </p>
      )}
      {items.length > 0 && (
        <ul
          className="m-0 flex max-w-md list-none flex-col border border-hair p-0"
          aria-label={t("portal.return.sponsorResults")}
        >
          {items.map((p) => (
            <li key={p.key} className="border-b border-hair last:border-b-0">
              <button
                type="button"
                className="touch-44 w-full px-3 py-2 text-left hover:bg-sel/60"
                onClick={() => setF({ ...f, sponsor_id: p.key, sponsor_name: p.name })}
              >
                {p.name}
              </button>
            </li>
          ))}
        </ul>
      )}
      {typed.length >= 2 && found.data && items.length === 0 && (
        <span role="status" className="text-[12.5px] text-muted">
          {t("portal.return.sponsorNone", { text: typed })}
        </span>
      )}
    </div>
  );
}
