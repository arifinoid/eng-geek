"use client";

import { useTranslations } from "next-intl";
import { Link } from "@/i18n/routing";
import { usePlan } from "@/lib/api";
import { useSelectedProfileId } from "@/lib/use-selected-profile";
import { ProfilePrompt } from "./profile-prompt";
import { SrsReview } from "./srs-review";

export function TodayView() {
  const t = useTranslations("today");
  const profileId = useSelectedProfileId();
  const plan = usePlan(profileId);

  if (profileId === undefined) return <ProfilePrompt />;
  if (plan.isPending) return <p className="text-zinc-500">{t("loading")}</p>;
  if (plan.isError || !plan.data) return <p className="text-red-600">{t("loadFailed")}</p>;

  const data = plan.data;
  const remaining = data.due_count - data.due_cards.length;

  return (
    <div className="flex flex-col gap-8">
      <section className="flex flex-col gap-1">
        <h2 className="text-xl font-semibold tracking-tight">{t("title")}</h2>
        <p className="text-sm text-zinc-500">
          {data.date} · {data.level}
        </p>
      </section>

      <section className="grid grid-cols-3 gap-3">
        <StatCard
          label={t("minutesTarget")}
          value={`${data.minutes_target}`}
          unit={t("minutes")}
        />
        <StatCard label={t("streak")} value={`${data.streak_days}`} unit={t("days")} />
        <StatCard
          label={t("weekMinutes")}
          value={`${data.week_minutes}`}
          unit={t("minutes")}
        />
      </section>

      <section className="flex flex-col gap-1">
        <h3 className="text-lg font-medium">{t("focusSkill")}</h3>
        <p className="text-sm text-zinc-500 capitalize">{data.focus_skill}</p>
      </section>

      <section className="flex flex-col gap-3">
        <h3 className="text-lg font-medium">{t("review")}</h3>
        {data.due_cards.length === 0 ? (
          <p className="text-sm text-zinc-500">{t("noDue")}</p>
        ) : (
          <SrsReview profileId={profileId} cards={data.due_cards} />
        )}
        {remaining > 0 ? (
          <p className="text-sm text-zinc-500">{t("moreDue", { count: remaining })}</p>
        ) : null}
      </section>

      <section className="flex flex-col gap-3">
        <h3 className="text-lg font-medium">{t("activities")}</h3>
        {data.activities.length === 0 ? (
          <p className="text-sm text-zinc-500">{t("noActivities")}</p>
        ) : (
          <ul className="flex flex-col gap-2">
            {data.activities.map((activity) => (
              <li key={activity.id}>
                <Link
                  href={`/practice/activities?id=${activity.id}`}
                  className="flex items-center justify-between rounded-lg border border-zinc-200 px-3 py-2 transition-colors hover:border-zinc-400 dark:border-zinc-800 dark:hover:border-zinc-600"
                >
                  <span className="flex flex-col">
                    <span className="font-medium">{activity.unit_title}</span>
                    <span className="text-sm text-zinc-500 capitalize">
                      {activity.skill} · {activity.type}
                    </span>
                  </span>
                  <span className="text-sm">{t("open")}</span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function StatCard({
  label,
  value,
  unit,
}: {
  label: string;
  value: string;
  unit?: string;
}) {
  return (
    <div className="flex flex-col gap-1 rounded-xl border border-zinc-200 p-3 dark:border-zinc-800">
      <span className="text-xs text-zinc-500">{label}</span>
      <span className="text-xl font-semibold">
        {value}
        {unit ? <span className="ml-1 text-xs font-normal">{unit}</span> : null}
      </span>
    </div>
  );
}
