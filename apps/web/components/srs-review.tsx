"use client";

import { useTranslations } from "next-intl";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import type { SrsCard } from "@eng-geek/api-client";
import { useReviewCard } from "@/lib/api";

const GRADES = [
  { value: 0, key: "forgot" },
  { value: 1, key: "hard" },
  { value: 2, key: "good" },
  { value: 3, key: "easy" },
] as const;

export function SrsReview({ profileId, cards }: { profileId: number; cards: SrsCard[] }) {
  const t = useTranslations("today");
  const queryClient = useQueryClient();
  const review = useReviewCard();
  const [index, setIndex] = useState(0);
  const [revealed, setRevealed] = useState(false);

  const card = cards[index];
  if (!card) {
    return <p className="text-sm text-zinc-500">{t("reviewDone")}</p>;
  }
  const vocabId = card.vocab_id;

  function grade(value: number) {
    review.mutate(
      { profileId, vocabId, grade: value },
      {
        onSuccess: () => {
          setRevealed(false);
          setIndex((current) => current + 1);
          void queryClient.invalidateQueries({ queryKey: ["plan", profileId] });
        },
      },
    );
  }

  return (
    <div className="flex flex-col gap-4 rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
      <div className="flex items-center justify-between text-sm text-zinc-500">
        <span>{t("reviewProgress", { done: index + 1, total: cards.length })}</span>
        <span>
          {card.interval_days} {t("days")}
        </span>
      </div>

      <div className="flex flex-col gap-1">
        <span className="text-2xl font-semibold tracking-tight">{card.term}</span>
        {revealed ? (
          <>
            <span className="text-lg">{card.meaning}</span>
            {card.example ? (
              <span className="text-sm text-zinc-500">{card.example}</span>
            ) : null}
          </>
        ) : (
          <button
            type="button"
            onClick={() => setRevealed(true)}
            className="self-start text-sm text-zinc-500 transition-colors hover:text-foreground"
          >
            {t("showMeaning")}
          </button>
        )}
      </div>

      {revealed ? (
        <div className="grid grid-cols-4 gap-2">
          {GRADES.map((option) => (
            <button
              key={option.value}
              type="button"
              disabled={review.isPending}
              onClick={() => grade(option.value)}
              className="rounded-lg border border-zinc-200 px-2 py-2 text-sm transition-colors hover:border-zinc-400 disabled:opacity-50 dark:border-zinc-800 dark:hover:border-zinc-600"
            >
              {t(option.key)}
            </button>
          ))}
        </div>
      ) : null}

      {review.isError ? <p className="text-sm text-red-600">{t("reviewFailed")}</p> : null}
    </div>
  );
}
