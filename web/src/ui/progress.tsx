import { type Key, useSpeech } from "../i18n";

export type StepState = "waiting" | "running" | "done" | "failed";

/** The steps of something that takes minutes. */
export function Steps({ steps }: { steps: { name: Key; state: StepState }[] }) {
  const { t } = useSpeech();
  return (
    <ol className="lines" aria-live="polite">
      {steps.map((s) => (
        <li key={s.name} className={`step ${s.state}`}>
          <span className="dot" aria-hidden="true" />
          <span className="grow">{t(s.name)}</span>
          <strong className={s.state === "failed" ? "bad" : s.state === "done" ? "good" : "soft"}>{t(`step.${s.state}`)}</strong>
        </li>
      ))}
    </ol>
  );
}
