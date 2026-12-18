// «Chiedi un chiarimento» (verifica di usabilità, C11). Sulla richiesta, in qualsiasi fase, chi la segue (demand
// manager, PMO, project manager, amministratore) scrive una domanda al richiedente: la trova in cima alla pagina della
// richiesta nel portale, risponde da lì e a chi ha chiesto arriva l'avviso. Non è un passaggio di fase (a differenza
// di «Rimanda indietro»): la richiesta resta dov'è. Qui si leggono anche le domande già fatte, con la risposta.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ElementDetail } from "../api";
import { reportApi } from "../reportApi";
import { ErrorNote, ago } from "../ui";
import { useT } from "../i18n/react";

/** Le domande della richiesta e se chi guarda può farne: la stessa query per il riquadro e per «Altro». */
export function useChiarimenti(detail: ElementDetail) {
  const el = detail.element;
  const key = el.key || el.id;
  const eligible = el.type === "business_request";
  const q = useQuery({
    queryKey: ["chiarimenti", key],
    queryFn: () => reportApi.clarifications(key),
    enabled: eligible,
  });
  return { key, eligible, q, canAsk: eligible && !!q.data?.can_ask };
}

/**
 * Il riquadro sta nella testata solo quando serve: con domande già fatte o mentre chi segue la richiesta ne scrive
 * una, scelta da «Altro → Chiedi un chiarimento» (struttura delle pagine: le azioni secondarie stanno in «Altro»).
 */
export function ChiediChiarimento({
  detail,
  open,
  setOpen,
}: {
  detail: ElementDetail;
  open: boolean;
  setOpen: (v: boolean) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const { key, eligible, q } = useChiarimenti(detail);
  const [text, setText] = useState("");
  const send = useMutation({
    mutationFn: () => reportApi.askClarification(key, text.trim()),
    onSuccess: () => {
      setOpen(false);
      setText("");
      void qc.invalidateQueries({ queryKey: ["chiarimenti", key] });
      void qc.invalidateQueries({ queryKey: ["activity"] });
    },
  });
  if (!eligible || !q.data) return null;
  const v = q.data;
  if (v.items.length === 0 && !(open && v.can_ask)) return null;
  const who = v.to.length > 0 ? v.to.join(", ") : t("portale.chiedi.noRequester");
  return (
    <section
      aria-labelledby="chiedi-chiarimento"
      className={`flex max-w-2xl min-w-0 flex-col gap-2 border-l-2 pl-3 text-[13px] ${open ? "border-flag" : "border-hair"}`}
      data-testid="chiedi-chiarimento"
    >
      <h3 id="chiedi-chiarimento" className={`m-0 text-[13px] ${open ? "font-semibold" : "font-normal text-muted"}`}>
        {t("portale.chiedi.title")}
      </h3>
      {v.items.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {v.items.map((c) => (
            <li
              key={c.id}
              className="flex flex-col gap-0.5"
              data-testid={c.answered_at ? "chiarimento-risposto" : "chiarimento-aperto"}
            >
              <span className="whitespace-pre-wrap">{c.question}</span>
              <span className="text-[12.5px] text-muted">
                {c.kind === "return"
                  ? t("portale.chiedi.returned", { when: ago(c.asked_at) })
                  : t("portale.chiedi.asked", { who, when: ago(c.asked_at) })}
              </span>
              {c.answered_at ? (
                <>
                  <span className="border-l-2 border-hair pl-2 whitespace-pre-wrap">{c.answer}</span>
                  <span className="text-[12.5px] text-muted">
                    {t("portale.chiedi.answered", { name: c.answered_by || who, when: ago(c.answered_at) })}
                  </span>
                </>
              ) : (
                <span className="text-[12.5px] font-semibold text-flag">{t("portale.chiedi.waiting")}</span>
              )}
            </li>
          ))}
        </ul>
      )}
      {v.can_ask && !open && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span className="text-muted">{t("portale.chiedi.teaser", { who })}</span>
          <button
            type="button"
            className="btn touch-44"
            onClick={() => setOpen(true)}
            data-testid="chiedi-chiarimento-ancora"
          >
            {t("portale.chiedi.open")}
          </button>
        </div>
      )}
      {v.can_ask && open && (
        <form
          className="flex flex-col gap-3"
          aria-label={t("portale.chiedi.open")}
          onSubmit={(e) => {
            e.preventDefault();
            if (text.trim()) send.mutate();
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("portale.chiedi.label")}</span>
            <textarea
              className="field min-h-[64px]"
              required
              maxLength={2000}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </label>
          <p className="m-0 text-muted">{t("portale.chiedi.hint", { who })}</p>
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary touch-44" disabled={!text.trim() || send.isPending}>
              {t("portale.chiedi.send")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
              {t("portale.chiedi.cancel")}
            </button>
          </div>
          <ErrorNote error={send.error} />
        </form>
      )}
    </section>
  );
}
