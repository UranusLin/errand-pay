"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import { getConnection, signTypedData } from "wagmi/actions";
import { isBusy, runCreateVault, runOwnerOp, type OwnerOpDeps, type OwnerOpRequest, type OwnerOpState } from "./ownerOp";
import { wagmiConfig } from "./wagmi";

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

function browserDeps(onState: (s: OwnerOpState) => void): OwnerOpDeps {
  return {
    fetch: (...a) => globalThis.fetch(...a),
    signTypedData: async (td) => {
      const { address } = getConnection(wagmiConfig);
      if (!address) throw new Error("Connect your wallet to sign.");
      return signTypedData(wagmiConfig, { account: address, ...td } as Parameters<typeof signTypedData>[1]);
    },
    sleep,
    uuid: () => crypto.randomUUID(),
    onState,
  };
}

/**
 * Binds one control to one owner-op flow: exposes the live state, runs at most one flow at a
 * time, and refreshes the given queries once the change is on chain.
 */
export function useOwnerOp(refresh: readonly (readonly unknown[])[]) {
  const qc = useQueryClient();
  const [state, setState] = useState<OwnerOpState>({ state: "idle" });
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  const set = useCallback((s: OwnerOpState) => alive.current && setState(s), []);

  const finish = useCallback(
    async (s: OwnerOpState) => {
      if (s.state === "indexed" || s.state === "mined-not-indexed") {
        await Promise.all(refresh.map((k) => qc.invalidateQueries({ queryKey: k })));
      }
      return s;
    },
    [qc, refresh],
  );

  const run = useCallback(
    async (req: OwnerOpRequest) => {
      if (isBusy(state)) return state;
      return finish(await runOwnerOp(req, browserDeps(set)));
    },
    [finish, set, state],
  );

  const createVault = useCallback(async () => {
    if (isBusy(state)) return state;
    return finish(await runCreateVault(browserDeps(set)));
  }, [finish, set, state]);

  const reset = useCallback(() => setState({ state: "idle" }), []);
  return { state, busy: isBusy(state), run, createVault, reset };
}
