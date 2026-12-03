import { QueryClient } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { abandonRecorder, createPendingTxStore, pendingTxs, pollPendingOnce } from "./pendingTxs";
import { SESSION_KEY, markSignedOut, probeSession, signOutRequest } from "./session";

const OWNER = "0x70997970C51812dc3A010C7d01b50e0d17dc79C8";

const problem = (status: number) =>
  new Response(JSON.stringify({ type: `urn:errand:problem:x`, title: "x", status, detail: "" }), {
    status,
    headers: { "content-type": "application/problem+json" },
  });
const ok = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "content-type": "application/json" } });
const fetchOf = (fn: (url: string) => Response | Promise<Response>) =>
  vi.fn(async (input: RequestInfo | URL) => fn(String(input))) as unknown as typeof fetch;

afterEach(() => pendingTxs.clearAll());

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
    pendingTxs.setActiveOwner(OWNER);
    abandonRecorder(OWNER)!("tx-2");
    expect(pendingTxs.list(OWNER).map((x) => x.id)).toEqual(["tx-2"]);
  });

  it("the silent-401 session probe clears pending ids", async () => {
    pendingTxs.setActiveOwner(OWNER);
    pendingTxs.add(OWNER, "tx-3");
    await expect(probeSession(fetchOf(() => problem(401)))).resolves.toBe("signed-out");
    expect(pendingTxs.list(OWNER)).toEqual([]);
  });

  it("a probe that succeeds keeps them", async () => {
    pendingTxs.setActiveOwner(OWNER);
    pendingTxs.add(OWNER, "tx-4");
    await expect(probeSession(fetchOf(() => ok({ items: [] })))).resolves.toBe("signed-in");
    expect(pendingTxs.list(OWNER)).toHaveLength(1);
  });

  it("a logout request that fails still clears locally, then surfaces the error", async () => {
    const qc = new QueryClient();
    qc.setQueryData(SESSION_KEY, "signed-in");
    pendingTxs.setActiveOwner(OWNER);
    pendingTxs.add(OWNER, "tx-5");
    await expect(signOutRequest(qc, fetchOf(() => problem(500)))).rejects.toThrow();
    expect(pendingTxs.list(OWNER)).toEqual([]);
    expect(qc.getQueryData(SESSION_KEY)).toBe("signed-out");
  });

  it("a logout that finds no session (401) is not an error", async () => {
    const qc = new QueryClient();
    await expect(signOutRequest(qc, fetchOf(() => problem(401)))).resolves.toBeUndefined();
    expect(qc.getQueryData(SESSION_KEY)).toBe("signed-out");
  });

  it("a 401 from the pending-tx poll drops the session and every id", async () => {
    pendingTxs.setActiveOwner(OWNER);
    pendingTxs.add(OWNER, "tx-6");
    pendingTxs.add(OWNER, "tx-7");
    const qc = new QueryClient();
    qc.setQueryData(SESSION_KEY, "signed-in");
    const onSettled = vi.fn();
    const f = fetchOf(() => problem(401));
    await pollPendingOnce(OWNER, ["tx-6", "tx-7"], { fetch: f, onSignedOut: () => markSignedOut(qc), onSettled });
    expect(qc.getQueryData(SESSION_KEY)).toBe("signed-out");
    expect(pendingTxs.list(OWNER)).toEqual([]);
    expect(f).toHaveBeenCalledTimes(1); // the pass stops at the 401
    expect(onSettled).not.toHaveBeenCalled();
  });

  it("the poll removes terminal and unknown ids and refreshes once per settled tx", async () => {
    pendingTxs.setActiveOwner(OWNER);
    for (const id of ["a", "b", "c"]) pendingTxs.add(OWNER, id);
    const onSettled = vi.fn();
    const f = fetchOf((url) => (url.endsWith("/a") ? ok({ status: "mined" }) : url.endsWith("/b") ? problem(404) : ok({ status: "sent" })));
    await pollPendingOnce(OWNER, ["a", "b", "c"], { fetch: f, onSignedOut: () => {}, onSettled });
    expect(pendingTxs.list(OWNER).map((x) => x.id)).toEqual(["c"]);
    expect(onSettled).toHaveBeenCalledTimes(1);
  });

  it("an op aborted or settling after sign-out records nothing", () => {
    pendingTxs.setActiveOwner(OWNER);
    const record = abandonRecorder(OWNER)!; // captured at run start, while signed in
    markSignedOut(new QueryClient()); // sign-out happens, then the unmount aborts the flow
    record("tx-late");
    expect(pendingTxs.list(OWNER)).toEqual([]);
  });

  it("an op abandoned after the session switched to another owner records nothing", () => {
    const store = createPendingTxStore(null, () => 0);
    store.setActiveOwner(OWNER);
    const record = abandonRecorder(OWNER, store)!;
    store.setActiveOwner("0x0000000000000000000000000000000000000002");
    record("tx-x");
    expect(store.list(OWNER)).toEqual([]);
  });
});
