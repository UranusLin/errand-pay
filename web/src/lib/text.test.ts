import { describe, expect, it } from "vitest";
import { cleanLabel } from "./text";

describe("cleanLabel", () => {
  it("strips bidi overrides/isolates and zero-width characters", () => {
    expect(cleanLabel("Aevum‮ riA‬")).toBe("Aevum riA");
    expect(cleanLabel("⁦Air⁩​‍﻿")).toBe("Air");
  });
  it("strips control characters and collapses whitespace", () => {
    expect(cleanLabel(" Aevum\n\tAir\u0007 ")).toBe("Aevum Air");
  });
  it("caps at 80 characters (code points)", () => {
    expect(cleanLabel("x".repeat(100))).toHaveLength(80);
    expect([...cleanLabel("🛫".repeat(90))]).toHaveLength(80);
  });
});
