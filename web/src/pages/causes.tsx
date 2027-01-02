import { type Key, useSpeech } from "../i18n";
import { Words } from "../ui/terms";

/** Estimates of what is wrong, each with one thing to do. */
export function Causes({ paths }: { paths: { id: string; cause?: string }[] }) {
  const { t } = useSpeech();
  const failing = paths.filter((p) => p.cause);
  if (failing.length === 0) return null;
  return (
    <div className="note">
      <strong>{t("cause.estimate")}</strong>
      <ul className="text">
        {failing.map((p) => (
          <li key={p.id}>
            <bdi>{t(`path.${p.id}` as Key)}</bdi>: <Words k={`cause.${p.cause}.text` as Key} /> {t(`cause.${p.cause}.do` as Key)}
          </li>
        ))}
      </ul>
    </div>
  );
}
