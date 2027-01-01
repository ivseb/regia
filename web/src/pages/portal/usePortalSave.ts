import { useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError, api } from "../../api";
import { payloadOf } from "../../components/fields";
import { type EntryView } from "../../api/portalCatalogApi";
import { reportApi, type PortalDraft, type PortalRequest } from "../../api/reportApi";
import { type Form } from "./PortalForm";
import type { Facts } from "../../lib/condition";

/** La richiesta in bozza da modificare: chiave, versione e cosa fare dopo il salvataggio (o l'annullamento). */
export type EditTarget = {
  key: string;
  id: string;
  version: number;
  /** Perché è tornata da te: resta in vista mentre la si modifica. */
  returned?: PortalRequest["returned"];
  /** Già inviata e non ancora presa in carico: si corregge, non si reinvia. */
  sent?: boolean;
  /** Il passaggio che la invia di nuovo («Invia»): l'ultimo passo «Controlla e invia» lo offre davvero. */
  send?: { to: string; label: string };
  onDone: (saved: boolean, sent?: boolean) => void;
};

type DraftInput = Pick<PortalDraft, "title" | "data"> & Partial<PortalDraft>;

type SaveOptions = {
  draft?: DraftInput;
  edit?: EditTarget;
  entry: EntryView;
  f: Form;
  custom: Record<string, unknown>;
  facts: Facts;
  step: number;
};

/** Il modulo accompagna sia la bozza sul server sia una richiesta già creata. Solo la bozza si salva a ogni passo. */
export function usePortalSave({ draft, edit, entry, f, custom, facts, step }: SaveOptions) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const std = new Set(entry.steps.flatMap((s) => s.fields.filter((x) => x.std).map((x) => x.key)));
  const [saved, setSaved] = useState<string | null>(draft?.updated_at ?? null);
  const body = (s: number) => {
    const data: Record<string, unknown> = {
      description: f.description,
      fields: payloadOf(entry.fields, custom, facts),
    };
    if (std.has("requesting_unit_id") && f.requesting_unit_id) data.requesting_unit_id = f.requesting_unit_id;
    if (std.has("driver") && f.driver) data.driver = f.driver;
    if (std.has("is_mandatory")) data.is_mandatory = f.is_mandatory;
    if (std.has("regulatory_deadline") && f.is_mandatory && f.regulatory_deadline)
      data.regulatory_deadline = f.regulatory_deadline;
    if (std.has("desired_date") && f.desired_date) data.desired_date = f.desired_date;
    if (entry.sponsor === "requester" && f.sponsor_id) {
      data.sponsor_id = f.sponsor_id;
      data.sponsor_name = f.sponsor_name;
    }
    return { entry: entry.key, type: entry.type, title: f.title, data, step: s };
  };
  // I salvataggi vanno in fila: il secondo «Avanti» non deve creare un'altra bozza mentre la prima nasce.
  const idRef = useRef<string | null>(draft?.id ?? null);
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  const persist = (b: ReturnType<typeof body>) => {
    const run = queue.current
      .catch(() => undefined)
      .then(async () => {
        let d: PortalDraft;
        try {
          d = await reportApi.saveDraft(idRef.current, b);
        } catch (e) {
          // Bozza cancellata altrove (un'altra scheda): i dati sono qui, se ne apre una nuova.
          if (!(e instanceof ApiError && e.status === 404 && idRef.current)) throw e;
          d = await reportApi.saveDraft(null, b);
        }
        idRef.current = d.id;
        return d;
      });
    queue.current = run;
    return run;
  };
  const ensureDraft = async () => (await persist(body(step))).id;
  const save = useMutation({
    mutationFn: (s: number) => persist(body(s)),
    onSuccess: (d) => {
      setSaved(d.updated_at);
      qc.invalidateQueries({ queryKey: ["portal"] });
    },
  });
  const updateRequest = () =>
    reportApi.updatePortalRequest(edit!.key, { title: f.title, data: body(step).data, version: edit!.version });
  const update = useMutation({
    mutationFn: updateRequest,
    onSuccess: () => edit!.onDone(true),
  });
  // Rimandata in bozza con una domanda: per reinviarla si risponde, e la risposta resta sulla richiesta.
  const [reply, setReply] = useState("");
  const needsReply = !!edit?.send && edit.returned?.kind === "back";
  // «Salva e invia»: le modifiche, poi il passaggio di invio, in un clic solo.
  const updateAndSend = useMutation({
    mutationFn: async () => {
      await updateRequest();
      if (needsReply) await reportApi.answerReturn(edit!.key, reply.trim());
      // Le modifiche restano salvate anche se l'invio non riesce: si riprova da «Invia» nella pagina della richiesta.
      return api.transition(edit!.id, edit!.send!.to).then(
        () => true,
        () => false,
      );
    },
    onSuccess: (sent) => edit!.onDone(true, sent),
  });
  const send = useMutation({
    mutationFn: async () => {
      const d = await persist(body(step));
      return reportApi.submitDraft(d.id);
    },
    onSuccess: (el) => {
      qc.invalidateQueries({ queryKey: ["portal"] });
      navigate({ to: "/portal/requests/$key", params: { key: el.key }, search: { sent: true } });
    },
  });

  return {
    ensureDraft,
    draftId: () => idRef.current,
    saved,
    save,
    update,
    updateAndSend,
    send,
    needsReply,
    reply,
    setReply,
  };
}
