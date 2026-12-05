import { describe, expect, it } from "vitest";
import { countWords, parseWritingFeedback } from "./writing";

describe("parseWritingFeedback", () => {
  it("parses a scored result", () => {
    const parsed = parseWritingFeedback({
      score: 0.75,
      criteria: [{ name: "task response", score: 0.8, comment: "Answers it." }],
      summary: "Good effort.",
    });
    expect(parsed).not.toBeNull();
    expect(parsed?.score).toBe(0.75);
    expect(parsed?.summary).toBe("Good effort.");
    expect(parsed?.criteria).toEqual([
      { name: "task response", score: 0.8, comment: "Answers it." },
    ]);
  });

  it("drops malformed criteria", () => {
    const parsed = parseWritingFeedback({
      score: 0.5,
      criteria: [{ name: "grammar", score: "high" }, "nonsense", { name: "task", score: 0.4 }],
    });
    expect(parsed?.criteria).toEqual([{ name: "task", score: 0.4, comment: "" }]);
  });

  it("returns null without a numeric score", () => {
    expect(parseWritingFeedback(null)).toBeNull();
    expect(parseWritingFeedback("nope")).toBeNull();
    expect(parseWritingFeedback({ summary: "no score" })).toBeNull();
  });
});

describe("countWords", () => {
  it("counts whitespace-separated words", () => {
    expect(countWords("one two three")).toBe(3);
    expect(countWords("  one   two  ")).toBe(2);
    expect(countWords("")).toBe(0);
  });
});
