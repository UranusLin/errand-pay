import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { abandonRecorder, pendingTxs } from "./pendingTxs";
import { markSignedOut } from "./session";

const OWNER = "0x70997970C51812dc3A010C7d01b50e0d17dc79C8";

describe("sign-out and pending tx ids", () => {
  it("signing out clears every pending tx id", () => {
    pendingTxs.add(OWNER, "tx-1");
    expect(pendingTxs.list(OWNER)).toHaveLength(1);
    markSignedOut(new QueryClient());
    expect(pendingTxs.list(OWNER)).toEqual([]);
  });

  it("nothing is recorded when the session owner is unknown", () => {
    expect(abandonRecorder(null)).toBeUndefined();
    expect(abandonRecorder(undefined)).toBeUndefined();
    abandonRecorder(OWNER)!("tx-2");
    expect(pendingTxs.list(OWNER).map((x) => x.id)).toEqual(["tx-2"]);
    pendingTxs.clearAll();
  });
});
