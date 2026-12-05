export type WritingFeedbackCriterion = {
  name: string;
  score: number;
  comment: string;
};

export type WritingFeedback = {
  score: number;
  criteria: WritingFeedbackCriterion[];
  summary: string;
};

/**
 * Parses the feedback JSON stored on an attempt. Returns null when the payload
 * is missing or has no numeric score, so the UI can fall back gracefully.
 */
export function parseWritingFeedback(raw: unknown): WritingFeedback | null {
  if (typeof raw !== "object" || raw === null) return null;
  const value = raw as Record<string, unknown>;
  if (typeof value.score !== "number") return null;

  const criteria = Array.isArray(value.criteria)
    ? value.criteria.flatMap((item): WritingFeedbackCriterion[] => {
        if (typeof item !== "object" || item === null) return [];
        const row = item as Record<string, unknown>;
        if (typeof row.name !== "string" || typeof row.score !== "number") return [];
        return [
          {
            name: row.name,
            score: row.score,
            comment: typeof row.comment === "string" ? row.comment : "",
          },
        ];
      })
    : [];

  return {
    score: value.score,
    criteria,
    summary: typeof value.summary === "string" ? value.summary : "",
  };
}

/** Counts whitespace-separated words, matching the server's minimum-length rule. */
export function countWords(text: string): number {
  return text.trim().split(/\s+/).filter(Boolean).length;
}
