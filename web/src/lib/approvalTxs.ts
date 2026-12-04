/**
 * On the approval path the money moves in the OWNER's approve transaction, not in the agent's
 * request transaction that the payment step carries. The approvals API has no resolve tx hash,
 * so the approve tx is known only when this session signed it: kept here (memory only).
 */
import { TX_HASH_RE } from "./chain";

export function paidTxLinks(p: { txHash: string | null; history: readonly string[] }, approveTx: string | null): { label: string; hash: string }[] {
  const viaApproval = p.history.includes("needs_approval");
  const out: { label: string; hash: string }[] = [];
  if (viaApproval && approveTx && TX_HASH_RE.test(approveTx)) out.push({ label: "Approval tx (moved the money)", hash: approveTx });
  if (p.txHash && TX_HASH_RE.test(p.txHash)) out.push({ label: viaApproval ? "Approval request tx" : "Payment tx", hash: p.txHash });
  return out;
}

export function createApprovalTxStore() {
  const txs = new Map<string, string>();
  const subs = new Set<() => void>();
  const key = (taskId: string, id: string) => `${taskId.toLowerCase()}#${id}`;
  return {
    record(taskId: string, id: string, txHash: string) {
      if (!TX_HASH_RE.test(txHash) || txs.get(key(taskId, id)) === txHash) return;
      txs.set(key(taskId, id), txHash);
      for (const f of subs) f();
    },
    get: (taskId: string, id: string): string | null => txs.get(key(taskId, id)) ?? null,
    subscribe(f: () => void) {
      subs.add(f);
      return () => void subs.delete(f);
    },
  };
}

export const approvalTxs = createApprovalTxStore();
