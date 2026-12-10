/**
 * The public replay at /demo: one real run recorded on 4 December 2026 on QDAY Aevum testnet
 * (chain 44005), and three other real outcomes from the same vault. Every hash below was checked
 * on chain (receipt status 1). Do not add a value here that is not on chain or in the recording.
 */
import type { RawStep } from "./timeline";
import recorded from "./demoRun.steps.json";

export type TxHash = `0x${string}`;

/** The 20 stored steps of the run, in the API's step shape. */
export const DEMO_STEPS: readonly RawStep[] = recorded as RawStep[];

export const DEMO_RUN = {
  recordedOn: "4 December 2026",
  request: "Book an economy flight from Taipei to Tokyo Narita on December 30, one adult. Budget 300 dollars.",
  route: { origin: "TPE", destination: "NRT" },
  /** tUSD8 per USD as the directory serves it ("0.01" = demo rate 1:100). */
  rate: "0.01",
  vault: "0x94991A3F2EBc2eF1D3a8f5D92bd2c974c7D993E9",
  merchant: { name: "Aevum Air", address: "0x9d99C70C04D6cc5Ed9550975F80C9fF7741a5fa5" },
  /** tUSD8 base units (6 decimals). */
  limits: {
    dailyLimit: 10_000_000n,
    autoApprove: 2_000_000n,
    taskBudget: 3_000_000n,
  },
  paid: 1_026_100n,
  bookingReference: "FHNP7P",
} as const;

export interface TrailEntry {
  title: string;
  detail: string;
  hash: TxHash;
}

/** The run's on-chain trail, oldest first. */
export const DEMO_TRAIL: readonly TrailEntry[] = [
  {
    title: "Task created",
    detail: "A 3 tUSD8 budget and a one-off session key for this errand.",
    hash: "0xcbc89fa16a1293a1e34f49d91c82fe6f77a3e836a2406a640932b81fdb20c9c5",
  },
  {
    title: "Agent paid into escrow",
    detail: "1.0261 tUSD8, under the 2 tUSD8 auto-approve line, so no approval was needed.",
    hash: "0x0c4db6fa7e76c9ef72c45f41a7c57555809c2fa2879f9616d10b9da46674d28a",
  },
  {
    title: "Merchant fulfilled the order",
    detail: "Booking reference FHNP7P, from the airline sandbox.",
    hash: "0x86f4d6cc7dcebc3e72c79408e0ae33d8ab1b994f5fe0ddca431eb360752ec88f",
  },
  {
    title: "Task closed",
    detail: "The session key is dead. 1.0261 of 3 tUSD8 spent.",
    hash: "0x985add1460d5061815719449ab599f7af906e6bc8f031e5cd7e4f4900b0ab00d",
  },
  {
    title: "Escrow released to the merchant",
    detail: "After the 10-minute dispute window.",
    hash: "0xba4b4922751a124191b7564cb3e12971e2aed859a918bea9337f1ff21cf99570",
  },
];

export type CaseTone = "pending" | "fail" | "neutral";

export interface GuardrailCase {
  id: string;
  title: string;
  amount: string;
  outcome: string;
  /** Pill tone and text for the final outcome. */
  tone: CaseTone;
  pill: string;
  txs: readonly { label: string; hash: TxHash }[];
}

/** Three other real outcomes from the same vault. */
export const DEMO_CASES: readonly GuardrailCase[] = [
  {
    id: "held-approved",
    title: "Held, then approved by the owner",
    amount: "1.0477 tUSD8",
    outcome: "The auto-approve line was 0.5 tUSD8, so the vault held the payment until the owner signed.",
    tone: "pending",
    pill: "Approved",
    txs: [
      { label: "Approval requested", hash: "0x568b57fc91303832eb23d273ea7414cab8ad2d1f677a2b5045e691665784ab3b" },
      { label: "Approved and paid", hash: "0x67af461a510e96c04c0aefc64d26e1be186dad5e6e67cb3cec4675a4ff0fcdce" },
    ],
  },
  {
    id: "held-rejected",
    title: "Held, then rejected by the owner",
    amount: "1.0394 tUSD8",
    outcome: "The owner said no. The task closed with 0 spent.",
    tone: "fail",
    pill: "Rejected",
    txs: [
      { label: "Approval requested", hash: "0x4f121cbe8143c48baf991761999e0156cb1e011fa6f8210250b89dbcef6a12e9" },
      { label: "Rejected", hash: "0xf3e0983c159a1bb3425530a93ebe98b429c790d33dba1352404a3c9f74220a2f" },
      { label: "Task closed, 0 spent", hash: "0x41559a439bb0458e765c05ab5be18305a316f123a55c172c2d1f08e1f2f62610" },
    ],
  },
  {
    id: "paid-refunded",
    title: "Paid, then refunded by the merchant",
    amount: "1.0370 tUSD8",
    outcome: "The money sat in escrow, not with the merchant, so a refund sent it back to the vault.",
    tone: "neutral",
    pill: "Refunded",
    txs: [
      { label: "Paid into escrow", hash: "0x855621fb036a9bbd69b00ad666238a8d8ddd12ff7908cb946427035ef2c4b577" },
      { label: "Refunded from escrow", hash: "0x6599e8ea93168cf522edef11d4766573fb61978b2a2b5e0ab2c545211989eccb" },
    ],
  },
];

export const DEMO_VIDEO = "https://youtu.be/fGC-SB47QeI";
export const DEMO_REPO = "https://github.com/UranusLin/errand-pay";

/** Every transaction hash on the page. */
export const allDemoHashes = (): TxHash[] => [...DEMO_TRAIL.map((t) => t.hash), ...DEMO_CASES.flatMap((c) => c.txs.map((t) => t.hash))];
