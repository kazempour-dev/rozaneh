import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";

import type { Refusal } from "../api/client";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { themes, useTheme } from "../theme";
import { explain, useNotices } from "./notices";
import { TermPage } from "./terms";

export function Mark({ dark = false }: { dark?: boolean }) {
  return (
    <svg width="28" height="32" viewBox="0 0 30 34" aria-hidden="true">
      <path d="M2 32V15a13 13 0 0 1 26 0v17z" fill={dark ? "#0B6E69" : "var(--main)"} />
      <path d="M10 32V17a5 5 0 0 1 10 0v15z" fill="#E9A23B" />
    </svg>
  );
}

export function LanguageButton() {
  const { t, language, switchTo } = useSpeech();
  const other = language === "fa" ? "en" : "fa";
  return (
    <button type="button" className="button quiet" lang={other} onClick={() => switchTo(other)}>
      {t("language.other")}
    </button>
  );
}

export function ThemeChoice() {
  const { t } = useSpeech();
  const [theme, setTheme] = useTheme();
  const id = useId();
  return (
    <div className="field">
      <label htmlFor={id}>{t("theme")}</label>
      <select id={id} value={theme} onChange={(e) => setTheme(themes.find((x) => x === e.target.value) ?? "system")}>
        {themes.map((x) => (
          <option key={x} value={x}>
            {t(`theme.${x}`)}
          </option>
        ))}
      </select>
      <p className="help">{t("theme.help")}</p>
    </div>
  );
}

interface PageProps {
  title: string;
  intro?: ReactNode;
  /** The guide that explains this page. */
  guide?: string;
  actions?: ReactNode;
  children: ReactNode;
}

function useTitle(title: string) {
  const { t } = useSpeech();
  useEffect(() => {
    document.title = `${title} · ${t("name")}`;
  }, [title, t]);
}

export function GuideLink({ guide }: { guide: string }) {
  const { t } = useSpeech();
  return (
    <a className="link small" href={to("help", guide)}>
      {t("guide.open")}
    </a>
  );
}

/** A page beside the main menu. */
export function Page({ title, intro, guide, actions, children }: PageProps) {
  useTitle(title);
  return (
    <TermPage key={title}>
      <main className="page" id="content" tabIndex={-1}>
        <header className="row spread top">
          <div className="grow">
            <h1>{title}</h1>
            {intro && <p className="soft">{intro}</p>}
            {guide && <GuideLink guide={guide} />}
          </div>
          <div className="row">{actions}</div>
        </header>
        {children}
      </main>
    </TermPage>
  );
}

/** A full page with one main action. */
export function Flow({ title, intro, guide, back = true, children }: PageProps & { back?: boolean }) {
  const { t } = useSpeech();
  useTitle(title);
  return (
    <TermPage key={title}>
      <main className="flow" id="content" tabIndex={-1}>
        <div className="row spread">
          <span className="brand">
            <Mark />
            {t("name")}
          </span>
          {back ? (
            <a className="link" href={to()}>
              {t("back.overview")}
            </a>
          ) : (
            <LanguageButton />
          )}
        </div>
        <header>
          <h1>{title}</h1>
          {intro && <p className="soft">{intro}</p>}
          {guide && <GuideLink guide={guide} />}
        </header>
        {children}
      </main>
    </TermPage>
  );
}

export function Card({ title, tone = "", children }: { title?: ReactNode; tone?: "" | "warm" | "night"; children: ReactNode }) {
  return (
    <section className={`card ${tone}`}>
      {title && <h2>{title}</h2>}
      {children}
    </section>
  );
}

export function Waiting({ error, retry }: { error?: Refusal; retry?: () => Promise<void> }) {
  const { t, known } = useSpeech();
  if (!error) return <p className="soft">{t("loading")}</p>;
  return (
    <div className="note bad" role="alert">
      <p>{explain(error, known)}</p>
      {retry && (
        <button type="button" className="button" onClick={() => void retry()}>
          {t("retry")}
        </button>
      )}
    </div>
  );
}

export function useCopy() {
  const { say, complain } = useNotices();
  return (text: string) => navigator.clipboard.writeText(text).then(() => say("copied"), complain);
}

export function CopyBox({ text, label }: { text: string; label: string }) {
  const { t } = useSpeech();
  const copy = useCopy();
  return (
    <div className="copy" dir="ltr">
      <code>{text}</code>
      <button type="button" aria-label={t("copy.what", { what: label })} onClick={() => void copy(text)}>
        {t("copy")}
      </button>
    </div>
  );
}

/** The server draws QR codes as SVG. An image cannot run scripts. */
export function QR({ svg, label }: { svg: string; label: string }) {
  return (
    <div className="qr">
      <img src={`data:image/svg+xml;utf8,${encodeURIComponent(svg)}`} alt={label} />
    </div>
  );
}

interface AskProps {
  title: string;
  children: ReactNode;
  yes: Key;
  danger?: boolean;
  close: () => void;
  run: () => Promise<unknown>;
  ready?: boolean;
}

/** Asks before something important happens. */
export function Ask({ title, children, yes, danger, close, run, ready = true }: AskProps) {
  const { t, known } = useSpeech();
  const [problem, setProblem] = useState<unknown>();
  const box = useRef<HTMLDialogElement>(null);
  const [busy, setBusy] = useState(false);
  const id = useId();
  useEffect(() => {
    const dialog = box.current;
    dialog?.showModal();
    return () => dialog?.close();
  }, []);
  const go = async () => {
    setBusy(true);
    setProblem(undefined);
    try {
      await run();
      close();
    } catch (error) {
      // Behind an open dialog, a notice would not be seen.
      setProblem(error);
      setBusy(false);
    }
  };
  return createPortal(
    <dialog ref={box} aria-labelledby={id} onCancel={close}>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault();
          e.stopPropagation();
          void go();
        }}
      >
        <h2 id={id}>{title}</h2>
        {children}
        {problem !== undefined && (
          <p className="error" role="alert">
            {explain(problem, known)}
          </p>
        )}
        <div className="row">
          <button type="submit" className={danger ? "button danger" : "button main"} disabled={busy || !ready}>
            {t(yes)}
          </button>
          <button type="button" className="button quiet" onClick={close}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </dialog>,
    document.body,
  );
}
