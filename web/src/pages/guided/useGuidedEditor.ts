import { useEffect, useRef, useState } from "react";
import { useQuery, useMutation } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useMe } from "../../shell";
import { useT } from "../../i18n/react";
import { ApiError } from "../../http";
import { reportApi } from "../../api/reportApi";
import { aiPatience } from "../../api/aiApi";
import {
  guidedApi,
  type Draft,
  type Edit,
  type Field,
  type Note,
  type Point,
  type TalkFile,
} from "../../api/guidedApi";
import { fieldsOf, report, titleOf } from "./guidedModel";
import { useGuidedAssistant } from "./useGuidedAssistant";

type Editing = { field: Point; text: string; revision: number };
export type GuidedEditorProps = {
  portalEntry?: string;
  d: Draft;
  dirty: (x: boolean) => void;
  close: () => void;
  first?: { file?: TalkFile };
  refresh: () => Promise<Draft | undefined>;
  update: (d?: Draft) => void;
};

/** Le revisioni e il testo non salvato restano condivisi tra domanda, anteprima e pubblicazione. */
export function useGuidedEditor({ portalEntry, d, dirty, close, first, refresh, update }: GuidedEditorProps) {
  const t = useT();
  const account = useMe().data;
  const me = account?.active_tenant;
  const tenant = me?.tenant_id;
  const company = account?.tenants.find((o) => o.tenant_id === tenant)?.name ?? "Regia";
  const owner = d.owner === me?.member_id || me?.permissions.includes("*");
  const internal = me?.permissions.some((p) => ["*", "element.read"].includes(p));
  const portal =
    (portalEntry !== undefined || !me?.permissions.some((p) => ["*", "element.write"].includes(p))) &&
    d.owner === me?.member_id;
  const entries = useQuery({ queryKey: ["portal"], queryFn: reportApi.portal, enabled: portal });
  const choices = entries.data?.entries.filter((x) => x.type === "business_request") ?? [];
  const [choice, choose] = useState(portalEntry ?? "");
  const entry = choices.find((x) => x.key === choice)?.key ?? (choices.length === 1 ? choices[0].key : "");
  const [edit, setEdit] = useState<Editing>();
  const [proposal, setProposal] = useState<{ revision: number; note: Note }>();
  const [consent, agree] = useState(false);
  const [review, showReview] = useState<{ title: string; text: string; revision: number }>();
  const [copy, setCopy] = useState(false);
  const [failed, copyFailed] = useState(false);
  const box = useRef<HTMLTextAreaElement>(null);
  const field = edit?.field ?? d.advice.next;
  const current = field !== "ready" ? (d.answers[field] ?? "") : "";
  const answer = edit?.text ?? current;
  const unsaved = !!review || answer !== current;
  const seq = fieldsOf(d);
  const count = seq.filter((k) => !!d.answers[k]).length;
  const assistant = useGuidedAssistant(tenant);
  const { status, online, blocked } = assistant;
  const navigate = useNavigate();
  const [alone, writeAlone] = useState(!first && !d.turns.length);
  const [typing, setTyping] = useState(false);
  const [waiting, setWaiting] = useState(false);
  const save = useMutation({
    mutationFn: (e: Edit) => guidedApi.save(d.id, tenant, review?.revision ?? edit?.revision ?? d.revision, e),
    onSuccess: (result, e) => {
      if (!["invite", "revoke"].includes(e.field)) {
        setEdit(undefined);
        showReview(undefined);
        dirty(false);
      }
      setCopy(false);
      setProposal(undefined);
      agree(false);
      update(result);
      // Dal racconto si passa dritti al modulo: ciò che manca lo mostra il modulo stesso.
      if (e.field === "publish" && d.turns.length && result?.portal && result.entry) {
        close();
        void navigate({ to: "/portal/new", search: { kind: result.entry, draft: result.portal } });
      }
    },
  });
  const suggest = useMutation({
    mutationFn: async () => ({
      revision: d.revision,
      note: await guidedApi.suggest(d.id, tenant, d.revision, AbortSignal.timeout(aiPatience)),
    }),
    onSuccess: (result) => {
      setProposal(result);
      agree(false);
    },
    onError: (error) => {
      agree(false);
      if (error instanceof ApiError && error.code === "ai.provider_billing") void status.refetch();
    },
  });
  const billing =
    assistant.paused || (suggest.error instanceof ApiError && suggest.error.code === "ai.provider_billing");
  const busy = save.isPending || suggest.isPending || waiting;
  const stale = !!((edit && edit.revision !== d.revision) || (review && review.revision !== d.revision));
  const conflict = save.error instanceof ApiError && save.error.status === 409;
  const proposed = proposal?.revision === d.revision ? proposal.note : undefined;
  useEffect(() => {
    dirty(unsaved || typing);
  }, [unsaved, typing, dirty]);
  const select = (k: Point, value?: string) => {
    if (busy || (unsaved && !window.confirm(t("ideaGuide.dirty")))) return;
    setEdit({ field: k, text: value ?? (k === "ready" ? "" : (d.answers[k] ?? "")), revision: d.revision });
    showReview(undefined);
    save.reset();
    requestAnimationFrame(() => {
      box.current?.focus();
      box.current?.scrollIntoView({ block: "nearest" });
    });
  };

  const left = seq.filter((k) => k !== field && !d.answers[k]);
  const title = titleOf(d) || t("ideaGuide.fallback"),
    body = report(t, d);
  const compare = async () => {
    await refresh();
    save.reset();
  };
  const original = d.answers.summary ? (["summary", ...seq.slice(1)] as Field[]) : [...seq];
  const official = !!(d.published || d.portal);
  const talkable = assistant.talks && d.stage === "idea" && !official;
  const talking = talkable && !alone;
  // Nel racconto accanto si legge solo ciò che c'è già, più il punto di cui si sta parlando.
  const about = d.turns.at(-1)?.about;
  const answers = d.answers as Record<string, string | undefined>;
  const lines = talking ? original.filter((k) => answers[k] || k === about || k === edit?.field) : original;
  const lit = talking ? (edit?.field ?? about) : field;
  const chosen = choices.find((x) => x.key === (entry || d.entry));
  const finish = () => {
    setEdit(undefined);
    // Con un solo modulo possibile non c'è nulla da scegliere: si va dove si controlla e si invia.
    if (portal && entry) save.mutate({ field: "publish", entry, title, text: body });
    else showReview({ title, text: body, revision: d.revision });
  };
  const finalText = official
    ? d.recent.find((row) => row.field === "publish" || row.field === "portal")?.text
    : undefined;
  const textOut = title + "\n\n" + (finalText || body);
  const typed = (k: Field) => (!official && edit?.field === k && edit.text.trim() ? edit.text : d.answers[k]);
  const download = useMutation({
    mutationFn: async (kind: "pdf" | "docx") => {
      const root = document.createElement("article");
      const add = (tag: "h1" | "h2" | "p", text: string) => {
        const block = document.createElement(tag);
        block.textContent = text;
        root.append(block);
      };
      add("h1", title);
      if (d.request) add("p", d.request);
      if (finalText) {
        finalText.split("\n").forEach((line) => add("p", line));
      } else {
        for (const k of original) {
          add("h2", t(`ideaGuide.label.${k}`));
          (d.answers[k] || t("ideaGuide.note")).split("\n").forEach((line) => add("p", line));
        }
      }
      const { downloadFile } = await import("../../lib/documentFile");
      await downloadFile(root, kind, {
        title,
        company,
        stamp: t("ideaGuide.format", { n: d.revision }),
        source: new URL(internal ? "/requests" : "/portal", location.origin).href,
      });
    },
  });
  // Ogni pannello riceve solo i dati che mostra e le operazioni che può avviare.
  return {
    d,
    close,
    first,
    refresh,
    update,
    body,
    t,
    me,
    tenant,
    owner,
    portal,
    entries,
    entry,
    edit,
    setEdit,
    review,
    showReview,
    field,
    current,
    unsaved,
    seq,
    count,
    assistant,
    writeAlone,
    setTyping,
    setWaiting,
    save,
    busy,
    stale,
    conflict,
    compare,
    official,
    talkable,
    talking,
    finish,
    preview: {
      d,
      t,
      copy,
      setCopy,
      failed,
      copyFailed,
      unsaved,
      busy,
      select,
      title,
      official,
      talking,
      lines,
      lit,
      chosen,
      finalText,
      textOut,
      typed,
      download,
    },
    question: {
      d,
      body,
      t,
      owner,
      portal,
      edit,
      setEdit,
      proposal,
      consent,
      agree,
      showReview,
      box,
      field,
      current,
      answer,
      unsaved,
      online,
      blocked,
      alone,
      writeAlone,
      save,
      suggest,
      billing,
      busy,
      stale,
      conflict,
      proposed,
      select,
      left,
      title,
      talkable,
      talking,
    },
    publication: {
      d,
      close,
      t,
      internal,
      portal,
      entries,
      choices,
      choose,
      entry,
      review,
      showReview,
      status,
      save,
      busy,
      stale,
      official,
    },
  };
}

export type GuidedEditorState = ReturnType<typeof useGuidedEditor>;
