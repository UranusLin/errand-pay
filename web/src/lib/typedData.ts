import type { TypedDataDefinition } from "viem";

/** The typed data exactly as POST /v1/vault/ops/prepare returns it (eth_signTypedData_v4 JSON). */
export interface WireTypedData {
  types: Record<string, { name: string; type: string }[]>;
  primaryType: string;
  domain: Record<string, unknown>;
  message: Record<string, unknown>;
}

export type ViemTypedData = TypedDataDefinition<Record<string, readonly { name: string; type: string }[]>, string> & {
  domain: Record<string, unknown>;
  message: Record<string, unknown>;
};

const INT_TYPE = /^u?int(\d*)$/;
const DEC = /^\d+$/;

function isObj(v: unknown): v is Record<string, unknown> {
  return !!v && typeof v === "object" && !Array.isArray(v);
}

function toBigInt(v: unknown, field: string): bigint {
  if (typeof v === "bigint") return v;
  if (typeof v === "number" && Number.isSafeInteger(v) && v >= 0) return BigInt(v);
  if (typeof v === "string" && DEC.test(v)) return BigInt(v);
  throw new Error(`typed data: field ${field} is not an unsigned integer`);
}

function convertStruct(
  types: Record<string, { name: string; type: string }[]>,
  typeName: string,
  value: unknown,
  path: string,
): Record<string, unknown> {
  const fields = types[typeName];
  if (!fields) throw new Error(`typed data: unknown type ${typeName}`);
  if (!isObj(value)) throw new Error(`typed data: ${path} is not an object`);
  const out: Record<string, unknown> = {};
  for (const f of fields) {
    out[f.name] = convertValue(types, f.type, value[f.name], `${path}.${f.name}`);
  }
  return out;
}

function convertValue(types: Record<string, { name: string; type: string }[]>, type: string, v: unknown, path: string): unknown {
  if (type.endsWith("]")) {
    const inner = type.slice(0, type.lastIndexOf("["));
    if (!Array.isArray(v)) throw new Error(`typed data: ${path} is not an array`);
    return v.map((x, i) => convertValue(types, inner, x, `${path}[${i}]`));
  }
  if (INT_TYPE.test(type)) {
    if (type.startsWith("int")) throw new Error(`typed data: signed ${type} at ${path} is not supported`);
    return toBigInt(v, path.slice(path.indexOf(".") + 1));
  }
  if (types[type]) return convertStruct(types, type, v, path);
  return v;
}

/**
 * Maps the backend's typed data to what viem's signTypedData / hashTypedData expect, without
 * rebuilding it: same domain, same types (minus EIP712Domain, which viem derives from the
 * domain), same primaryType, same message, with unsigned integer fields as bigint. The input is
 * not mutated. A golden test pins the digest to the Go/Solidity known-answer vector.
 */
export function toViemTypedData(input: unknown): ViemTypedData {
  if (!isObj(input) || !isObj(input.types) || !isObj(input.domain) || !isObj(input.message) || typeof input.primaryType !== "string") {
    throw new Error("typed data: malformed");
  }
  const wire = input as unknown as WireTypedData;
  const { EIP712Domain: _domainType, ...types } = wire.types;
  if (!types[wire.primaryType]) throw new Error(`typed data: primaryType ${wire.primaryType} has no type definition`);
  const typesCopy: Record<string, { name: string; type: string }[]> = {};
  for (const [k, fields] of Object.entries(types)) typesCopy[k] = fields.map((f) => ({ name: f.name, type: f.type }));
  return {
    domain: { ...wire.domain },
    types: typesCopy,
    primaryType: wire.primaryType,
    message: convertStruct(typesCopy, wire.primaryType, wire.message, "message"),
  } as ViemTypedData;
}
