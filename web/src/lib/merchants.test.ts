import { describe, expect, it, vi } from "vitest";
import { fetchKnownMerchants } from "./merchants";

const ok = {
  items: [
    { name: "Aevum Air", merchant: "0x70997970C51812dc3A010C7d01b50e0d17dc79C8", rate: "0.01", allowlisted: false },
    { name: "Bad", merchant: "not-an-address", rate: "1", allowlisted: true },
  ],
};

function mk(res: Response | Error) {
  return vi.fn(async () => {
    if (res instanceof Error) throw res;
    return res;
  }) as unknown as typeof fetch;
}

describe("merchant directory rate", () => {
  it("prefers the top-level rate, else a merchant that agrees with the server", async () => {
    const { fetchMerchantDirectory, directoryRate } = await import("./merchants");
    const withRate = await fetchMerchantDirectory(mk(new Response(JSON.stringify({ ...ok, rate: "0.02" }), { status: 200 })));
    expect(withRate?.rate).toBe("0.02");
    expect(directoryRate(withRate)).toBe("0.02");
    const without = await fetchMerchantDirectory(mk(new Response(JSON.stringify(ok), { status: 200 })));
    expect(without?.rate).toBeNull();
    expect(directoryRate(without)).toBe("0.01");
    const bad = await fetchMerchantDirectory(mk(new Response(JSON.stringify({ ...ok, rate: "1e9" }), { status: 200 })));
    expect(bad?.rate).toBeNull();
    expect(directoryRate({ items: [{ ...without!.items[0]!, rateMismatch: true }], rate: null })).toBeNull();
  });
});

describe("fetchKnownMerchants", () => {
  it("returns validated items and drops malformed ones", async () => {
    const out = await fetchKnownMerchants(mk(new Response(JSON.stringify(ok), { status: 200 })));
    expect(out).toEqual([{ ...ok.items[0], rateMismatch: false }]);
  });

  it.each([404, 503, 500, 401])("hides the strip (null) on %i", async (status) => {
    const res = new Response(JSON.stringify({ type: "x", title: "t", status }), {
      status,
      headers: { "content-type": "application/problem+json" },
    });
    expect(await fetchKnownMerchants(mk(res))).toBeNull();
  });

  it("hides the strip on a network error or a non-JSON body", async () => {
    expect(await fetchKnownMerchants(mk(new TypeError("Failed to fetch")))).toBeNull();
    expect(await fetchKnownMerchants(mk(new Response("<html>", { status: 200 })))).toBeNull();
    expect(await fetchKnownMerchants(mk(new Response(JSON.stringify({ nope: 1 }), { status: 200 })))).toBeNull();
  });

  it("does not trigger the global signed-out handler", async () => {
    const { setUnauthorizedHandler } = await import("./api");
    const spy = vi.fn();
    setUnauthorizedHandler(spy);
    await fetchKnownMerchants(mk(new Response("{}", { status: 401 })));
    expect(spy).not.toHaveBeenCalled();
    setUnauthorizedHandler(null);
  });
});
