import { parseAbi } from "viem";

/**
 * The AgentVault owner functions the backend may relay (core/vaultops OwnerOpNames; the `op`
 * names in docs/api.md). Signatures from contracts/src/AgentVault.sol and VaultTypes.sol; the
 * test pins each selector to the compiled artifact. Used only to DECODE what the server prepared.
 */
export const VAULT_OWNER_ABI = parseAbi([
  "function setRules((uint128 dailyLimit, uint128 autoApproveThreshold, bool paused) newRules)",
  "function setPayee(address payee, bool allowed)",
  "function setPaused(bool paused_)",
  "function withdraw(address to, uint128 amount)",
  "function createTask((bytes32 taskId, address sessionKey, uint128 budget, uint128 hotAllowance, uint64 expiry, address[] merchants, uint128 maxPerPurchase, bytes32 constraintsHash) intent)",
  "function revokeTask(bytes32 taskId)",
  "function closeTask(bytes32 taskId)",
  "function requestCloseChannel(bytes32 channelId)",
  "function approve(uint256 id)",
  "function reject(uint256 id)",
  "function confirmOrder(bytes32 orderKey)",
  "function disputeOrder(bytes32 orderKey)",
]);

export const OWNER_OP_NAMES = [
  "setRules",
  "setPayee",
  "setPaused",
  "withdraw",
  "createTask",
  "revokeTask",
  "closeTask",
  "requestCloseChannel",
  "approve",
  "reject",
  "confirmOrder",
  "disputeOrder",
] as const;
