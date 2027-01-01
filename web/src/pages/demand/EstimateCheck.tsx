// La verifica della stima, accanto all'importo: chi conosce il lavoro la conferma o ne propone un'altra, e chi segue la
// richiesta decide se usarla.
import { useState, type FormEvent, type ReactNode } from "react";
import type { ElementDetail } from "../../api";
import { requestQuestionsApi, type EstimateCheck, type EstimateProposal } from "../../api/requestQuestionsApi";
import { ErrorNote, date, euroRange } from "../../components/ui";
import { MoneyInput } from "../../components/MoneyInput";
import { amountText, moneyExact, parseAmount } from "../../lib/money";
import { useT } from "../../i18n/react";
import { useRequestChange, useRequestSummary } from "./requestPage";

const LINK = "min-h-6 text-left text-accent underline";
const MAX_REASON = 1000;

/** Su una cifra da decidere non si arrotonda. */
const exact = (p: EstimateProposal) =>
  p.low_cents == null || p.low_cents === p.high_cents
    ? moneyExact(p.high_cents)
    : `${moneyExact(p.low_cents)} – ${moneyExact(p.high_cents)}`;

type Props = { detail: ElementDetail; check: EstimateCheck };

/** Un modulo breve con il motivo obbligatorio; `children` sono gli altri campi. */
function ReasonForm({
  label,
  save,
  close,
  children,
  ready = true,
  pending,
  error,
}: {
  label: string;
  save: (reason: string) => void;
  close: () => void;
  children?: ReactNode;
  ready?: boolean;
  pending: boolean;
  error: unknown;
}) {
  const t = useT();
  const [reason, write] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save(reason);
  };
  return (
    <form className="flex w-full flex-col gap-2.5" onSubmit={submit}>
      {children}
      <label className="flex flex-col gap-1">
        <span className="label">{label}</span>
        <textarea
          className="field min-h-20"
          required
          maxLength={MAX_REASON}
          value={reason}
          onChange={(e) => write(e.target.value)}
        />
      </label>
      <ErrorNote error={error} />
      <span className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={pending || !ready || !reason.trim()}>
          {t("requestPage.estimate.send")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {t("work.elementpage.cancel")}
        </button>
      </span>
    </form>
  );
}

/** `keep` parte dalla stima di adesso: chi dice che i soldi non bastano di solito non ne ha un'altra. */
function Propose({ detail, close, keep }: { detail: ElementDetail; close: () => void; keep?: boolean }) {
  const t = useT();
  const [low, setLow] = useState(keep ? amountText(detail.demand?.estimate_low_cents) : "");
  const [high, setHigh] = useState(keep ? amountText(detail.demand?.estimate_high_cents) : "");
  const change = useRequestChange(detail, (reason: string) =>
    requestQuestionsApi.propose(detail.element.id, {
      low_cents: parseAmount(low),
      high_cents: parseAmount(high) ?? 0,
      reason,
    }),
  );
  return (
    <ReasonForm
      label={t(keep ? "requestPage.estimate.whyShort" : "requestPage.estimate.why")}
      save={(reason) => change.mutate(reason, { onSuccess: close })}
      close={close}
      ready={parseAmount(high) != null}
      pending={change.isPending}
      error={change.error}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t("requestPage.estimate.high")}</span>
        <MoneyInput required autoFocus value={high} onValue={setHigh} />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("requestPage.estimate.low")}</span>
        <MoneyInput value={low} onValue={setLow} />
      </label>
    </ReasonForm>
  );
}

function Proposal({ detail, p, locked }: { detail: ElementDetail; p: EstimateProposal; locked?: boolean }) {
  const t = useT();
  const [keeping, keep] = useState(false);
  const d = detail.demand;
  const answer = useRequestChange(detail, (v: { accept: boolean; reason: string }) =>
    requestQuestionsApi.answerProposal(detail.element.id, {
      ...v,
      low_cents: p.low_cents,
      high_cents: p.high_cents,
    }),
  );
  const withdraw = useRequestChange(detail, () => requestQuestionsApi.withdrawProposal(detail.element.id));
  const now = euroRange(d?.estimate_low_cents ?? null, d?.estimate_high_cents ?? null);
  return (
    <div
      className="flex w-full flex-col items-start gap-1.5 border-l-[3px] border-flag pl-2.5"
      data-testid="stima-proposta"
    >
      <span>{t(p.same ? "requestPage.estimate.same" : "requestPage.estimate.proposed", { who: p.by })}</span>
      <span className="text-[15.5px] font-bold">{exact(p)}</span>
      <span className="break-words whitespace-pre-wrap">«{p.reason}»</span>
      {p.can_decide && !keeping && (
        <span className="flex flex-wrap gap-2 pt-1">
          {!locked && (
            <button
              type="button"
              className="btn btn-primary"
              disabled={answer.isPending}
              onClick={() => answer.mutate({ accept: true, reason: "" })}
            >
              {t("requestPage.estimate.use")}
            </button>
          )}
          <button type="button" className="btn" onClick={() => keep(true)}>
            {t("requestPage.estimate.keep", { amount: now })}
          </button>
        </span>
      )}
      {p.can_decide && keeping && (
        <ReasonForm
          label={t("requestPage.estimate.whyKeep", { amount: now })}
          save={(reason) => answer.mutate({ accept: false, reason })}
          close={() => keep(false)}
          pending={answer.isPending}
          error={answer.error}
        />
      )}
      {(p.same || locked) && <span className="text-muted">{t("requestPage.estimate.signerReads")}</span>}
      {!p.can_decide && p.who && (
        <span className="text-muted">{t("requestPage.estimate.decides", { who: p.who })}</span>
      )}
      {p.own && (
        <button type="button" className={LINK} disabled={withdraw.isPending} onClick={() => withdraw.mutate(undefined)}>
          {t("requestPage.estimate.withdraw")}
        </button>
      )}
      <ErrorNote error={withdraw.error ?? (keeping ? null : answer.error)} />
    </div>
  );
}

/** Chi la verifica: la conferma così com'è, o scrive la sua. */
function Verify({ detail, check }: Props) {
  const t = useT();
  const [proposing, propose] = useState(false);
  const d = detail.demand;
  const change = useRequestChange(detail, (on: boolean) =>
    requestQuestionsApi.verify(detail.element.id, on, d?.estimate_low_cents, d?.estimate_high_cents),
  );
  if (proposing) return <Propose detail={detail} close={() => propose(false)} />;
  return (
    <>
      {check.verified ? (
        <button type="button" className={LINK} disabled={change.isPending} onClick={() => change.mutate(false)}>
          {t("requestPage.unverify")}
        </button>
      ) : (
        <span className="flex flex-wrap gap-2 pt-1">
          <button type="button" className="btn" disabled={change.isPending} onClick={() => change.mutate(true)}>
            {t("requestPage.verify")}
          </button>
          <button type="button" className="btn" onClick={() => propose(true)}>
            {t("requestPage.estimate.disagree")}
          </button>
        </span>
      )}
      <ErrorNote error={change.error} />
    </>
  );
}

/** La campagna ha dato meno di quanto chiesto: chi conosce il lavoro può dirlo prima che il budget sia firmato. */
function NotEnough({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const [open, show] = useState(false);
  if (open) return <Propose keep detail={detail} close={() => show(false)} />;
  return (
    <button type="button" className="btn mt-1" onClick={() => show(true)}>
      {t("requestPage.estimate.notEnough")}
    </button>
  );
}

export function EstimateStatus({ detail, check }: Props) {
  const t = useT();
  const p = check.proposal;
  if (p && !p.declined)
    return (
      <div className="w-full pt-1 text-[12.5px]">
        <Proposal detail={detail} p={p} locked={check.locked} />
      </div>
    );
  const objects = check.can_object && (check.verified || !check.can_verify);
  if (!check.expected && !check.verified && !objects) return null;
  return (
    <div className="flex w-full flex-col items-start gap-1 text-[12.5px]">
      {p?.declined ? (
        <>
          <span className="break-words">{t("requestPage.estimate.declined", { who: p.by, amount: exact(p) })}</span>
          <span className="break-words text-muted">
            {t("requestPage.estimate.kept", { who: p.declined_by ?? "", reason: p.declined })}
          </span>
        </>
      ) : !check.expected && !check.verified ? null : (
        <span className={check.verified ? "text-ok" : "text-flag"}>
          {check.verified
            ? t("requestPage.verified", { who: check.by ?? "", date: date(check.at) })
            : check.who
              ? t("requestPage.toVerify", { who: check.who })
              : t("requestPage.toVerifyNobody")}
        </span>
      )}
      {check.can_verify && <Verify detail={detail} check={check} />}
      {objects && <NotEnough detail={detail} />}
    </div>
  );
}

/** In testata, prima di «serve il budget approvato»: il budget si scrive sulla stima, quindi prima si chiude quella. */
export function EstimateFirst({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const c = useRequestSummary(detail).data?.estimate_check;
  if (!c?.expected || c.verified || c.proposal?.declined) return null;
  const p = c.proposal;
  const text = p
    ? p.mine
      ? t("requestPage.estimate.first.decide", { who: p.by })
      : p.who && t("requestPage.estimate.first.wait", { who: p.who })
    : c.mine
      ? t("requestPage.estimate.first.verify")
      : c.who && t("requestPage.estimate.first.waitCheck", { who: c.who });
  if (!text) return null;
  return (
    <li className="text-fg" data-testid="prima-la-stima">
      {text}
    </li>
  );
}
