"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useState } from "react";
import {
  abortableSleep,
  createOwnerOpRunner,
  isBusy,
  runCreateVault,
  runOwnerOp,
  type OwnerOpRequest,
  type OwnerOpState,
} from "./ownerOp";
import { useVault } from "./queries";
import { useSessionOwner } from "./session";
import { abandonRecorder } from "./pendingTxs";
import { checkVault } from "./vaultCheck";
import { signTypedDataWithWallet } from "./walletSign";

/**
 * Binds one control to one owner-op flow: exposes the live state, runs at most one flow at a
 * time (guarded by the runner, not by render state), aborts on unmount, checks the connected
 * account against the session owner before any signature, and refreshes the given queries once
 * the change is on chain.
 */
export function useOwnerOp(refresh: readonly (readonly unknown[])[]) {
  const qc = useQueryClient();
  const [state, setState] = useState<OwnerOpState>({ state: "idle" });
  const vault = useVault().data?.vault;
  const owner = useSessionOwner();
  const [runner] = useState(() =>
    createOwnerOpRunner(
      {
        fetch: (...a) => globalThis.fetch(...a),
        // Replaced per run with the current session owner (see run()).
        signTypedData: (v) => signTypedDataWithWallet(v, null),
        sleep: abortableSleep,
        uuid: () => crypto.randomUUID(),
        now: () => Date.now(),
      },
      setState,
    ),
  );
  useEffect(() => () => runner.abort(), [runner]);

  const finish = useCallback(
    async (s: OwnerOpState | null) => {
      if (s && (s.state === "indexed" || s.state === "mined-not-indexed")) {
        await Promise.all(refresh.map((k) => qc.invalidateQueries({ queryKey: k })));
      }
      return s ?? { state: "idle" as const };
    },
    [qc, refresh],
  );

  const run = useCallback(
    /**
     * `opts.onState` is a synchronous tap: called with every state as it is emitted, BEFORE the
     * runner goes on (so "relaying" is seen before the relay POST is issued). Use it to record
     * facts that must survive a fast failure or a reload; React state may batch them away.
     */
    async (req: Omit<OwnerOpRequest, "vault">, opts: { onState?: (s: OwnerOpState) => void } = {}): Promise<OwnerOpState> => {
      if (!vault) {
        const s: OwnerOpState = { state: "error", message: "Your vault isn't loaded yet. Reload and try again." };
        setState(s);
        return s;
      }
      return finish(
        await runner.start((deps) =>
          runOwnerOp(
            { ...req, vault },
            {
              ...deps,
              onState: (s) => {
                try {
                  opts.onState?.(s);
                } catch {
                  // A tap must never abort signing.
                }
                deps.onState?.(s);
              },
              signTypedData: (v) => signTypedDataWithWallet(v, owner),
              // vaultOf(owner) needs the owner; without a known owner the check is skipped.
              checkVault: owner ? (v) => checkVault(owner, v) : undefined,
              // Recorded only under a known owner (cleared on sign-out).
              onAbandoned: abandonRecorder(owner),
            },
          ),
        ),
      );
    },
    [finish, owner, runner, vault],
  );

  const createVault = useCallback(
    async () =>
      finish(
        await runner.start((deps) =>
          runCreateVault({ ...deps, onAbandoned: abandonRecorder(owner) }),
        ),
      ),
    [finish, owner, runner],
  );

  const reset = useCallback(() => {
    if (!runner.busy) setState({ state: "idle" });
  }, [runner]);
  return { state, busy: isBusy(state), run, createVault, reset };
}
