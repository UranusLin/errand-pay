"use client";

import { useEffect, useReducer } from "react";
import { problemMessage } from "@/lib/api";
import { APPROVALS_ALL_KEY, APPROVALS_PENDING_KEY, AGENT_TASKS_KEY, ORDERS_KEY } from "@/lib/agentQueries";
import { approvalTxs } from "@/lib/approvalTxs";
import { approvalSubject, cardDisabled, cardReducer, initialCard, type Approval, type CardOp } from "@/lib/approvals";
import { revertCopy } from "@/lib/revertCopy";
import type { OwnerOpState } from "@/lib/ownerOp";
import { useOwnerOp } from "@/lib/useOwnerOp";
import { OpStatus } from "../OpStatus";
import { Button, cx } from "../ui";

const REFRESH = [APPROVALS_PENDING_KEY, APPROVALS_ALL_KEY, AGENT_TASKS_KEY, ORDERS_KEY] as const;

function pendingPredicate(id: string) {
  return (b: unknown) => {
    const items = (b as { items?: { id?: unknown }[] } | null)?.items ?? [];
    return !items.some((x) => String(x.id) === id);
  };
}

function failMessage(s: OwnerOpState): string | undefined {
  if (s.state === "failed") return revertCopy(s.errorName, s.reason);
  if (s.state === "rejected") return "You declined the signature. Nothing was sent.";
  if (s.state === "error") return s.problem ? problemMessage(s.problem) : s.message;
  return undefined;
}

/**
 * Approve / Reject one approval through runOwnerOp (id-only, with the dashboard's record as the
 * summary's subject). Disabled from the click until the op is terminal; after it is on chain the
 * card stays (held) until the INDEXED pending list no longer has it.
 */
export function ApprovalDecision({
  approval,
  stillPending,
  merchantName,
  rate,
  prompt,
  expired = false,
  size = "md",
}: {
  approval: Pick<Approval, "id" | "merchant" | "amount" | "taskId" | "orderId" | "status">;
  /** From the indexed pending list (undefined while it loads). */
  stillPending: boolean | undefined;
  merchantName?: string;
  rate: string | null;
  prompt?: string;
  /** Past the 24 h TTL: only Reject (releases the reserved budget). */
  expired?: boolean;
  size?: "md" | "lg";
}) {
  const op = useOwnerOp(REFRESH);
  const [card, dispatch] = useReducer(cardReducer, initialCard);

  useEffect(() => {
    if (stillPending !== undefined) dispatch({ type: "server", stillPending });
  }, [stillPending]);
  useEffect(() => {
    if (card.phase !== "held") return;
    const t = setInterval(() => dispatch({ type: "tick", now: Date.now() }), 2000);
    return () => clearInterval(t);
  }, [card.phase]);

  const decide = async (which: CardOp) => {
    if (cardDisabled(card)) return;
    dispatch({ type: "click", op: which });
    const out = await op.run({
      op: which,
      params: { id: approval.id },
      confirm: { path: "/api/v1/approvals?status=pending", predicate: pendingPredicate(approval.id) },
      subject: approvalSubject(approval as Approval, { merchantName, rate, prompt }),
      names: merchantName ? { [approval.merchant.toLowerCase()]: merchantName } : undefined,
    });
    // The approve tx is the one that moves the money: the paid row links it (this session only).
    if (which === "approve" && "txHash" in out && out.txHash) approvalTxs.record(approval.taskId, approval.id, out.txHash);
    dispatch({ type: "settled", outcome: out.state, message: failMessage(out), now: Date.now() });
  };

  const disabled = cardDisabled(card) || op.busy;
  const which = card.phase === "running" || card.phase === "held" || card.phase === "gone" ? card.op : null;
  const big = size === "lg";
  // The indexed list no longer has it (decided here or elsewhere): no more buttons.
  const decided = stillPending === false && card.phase !== "running";
  return (
    <div data-testid={`approval-decision-${approval.id}`} data-phase={decided ? "decided" : card.phase}>
      {decided ? (
        <p className="text-sm font-medium text-ink" data-testid="approval-decided">
          {which === "reject" ? "Rejected." : which === "approve" ? "Approved." : "Decided."} Waiting for the agent to continue…
        </p>
      ) : null}
      <div className={cx("flex gap-2", decided && "hidden", big ? "flex-col-reverse min-[420px]:flex-row" : "flex-wrap")}>
        {expired ? null : (
          <Button
            variant="primary"
            busy={which === "approve" && card.phase === "running"}
            disabled={disabled}
            onClick={() => void decide("approve")}
            className={cx(big && "min-h-12 flex-1 text-base")}
          >
            Approve
          </Button>
        )}
        <Button
          variant="secondary"
          busy={which === "reject" && card.phase === "running"}
          disabled={disabled}
          onClick={() => void decide("reject")}
          className={cx(big && "min-h-12 flex-1 text-base")}
        >
          {expired ? "Reject and release the budget" : "Reject"}
        </Button>
      </div>
      <OpStatus
        state={op.state}
        success={which === "reject" ? "Rejected. The reserved budget is released." : "Approved. The agent continues."}
        className="text-sm"
      />
      {card.phase === "idle" && card.notice ? <p className="mt-2 text-sm text-pending">{card.notice}</p> : null}
    </div>
  );
}
