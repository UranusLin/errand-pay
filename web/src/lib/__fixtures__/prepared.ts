import { encodeFunctionData, keccak256, type Hex } from "viem";
import { VAULT_OWNER_ABI } from "../vaultAbi";

export const FIXTURE_VAULT = "0x000000000000000000000000000000000000fA17";
export const FIXTURE_NOW_S = 2_000_000_000 - 600; // the golden deadline is 10 min ahead

/** Builds a prepare response in exactly the shape of core/vaultops PrepareOwnerOp. */
export function preparedFor(
  data: Hex,
  opts: { vault?: string; nonce?: string; deadline?: string; chainId?: number } = {},
) {
  const nonce = opts.nonce ?? "1";
  const deadline = opts.deadline ?? "2000000000";
  return {
    typedData: {
      types: {
        EIP712Domain: [
          { name: "name", type: "string" },
          { name: "version", type: "string" },
          { name: "chainId", type: "uint256" },
          { name: "verifyingContract", type: "address" },
        ],
        OwnerOp: [
          { name: "dataHash", type: "bytes32" },
          { name: "nonce", type: "uint256" },
          { name: "deadline", type: "uint64" },
        ],
      },
      primaryType: "OwnerOp",
      domain: { name: "AgentVault", version: "1", chainId: opts.chainId ?? 44005, verifyingContract: opts.vault ?? FIXTURE_VAULT },
      message: { dataHash: keccak256(data), nonce, deadline },
    },
    nonce,
    deadline,
    data: data as string,
  };
}

export function calldata(functionName: string, args: readonly unknown[]): Hex {
  return encodeFunctionData({ abi: VAULT_OWNER_ABI, functionName, args } as Parameters<typeof encodeFunctionData>[0]);
}
