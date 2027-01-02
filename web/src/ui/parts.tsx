import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";

import type { Refusal } from "../api/client";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { explain, useNotices } from "./notices";
import { TermPage } from "./terms";

export function Mark({ dark = false }: { dark?: boolean }) {
  return (
    <svg width="28" height="32" viewBox="0 0 30 34" aria-hidden="true">
      <path d="M2 32V15a13 13 0 0 1 26 0v17z" fill={dark ? "#57C2B8" : "var(--main)"} />
      <path d="M10 32V17a5 5 0 0 1 10 0v15z" fill="#F4AC3C" />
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

interface PageProps {
  title: string;
  intro?: ReactNode;
  /** The guide that explains this page. */
  guide?: string;
  actions?: ReactNode;
  /** The page above this one, for pages without a tab. */
  back?: string[];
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
export function Page({ title, intro, guide, actions, back, children }: PageProps) {
  const { t } = useSpeech();
  useTitle(title);
  return (
    <TermPage key={title}>
      <main className="page" id="content" tabIndex={-1}>
        <header className="row spread heading">
          <div className="grow">
            {back && (
              <a className="link small back" href={to(...back)}>
                {t("back")}
              </a>
            )}
            <div className="title">
              <h1>{title}</h1>
              {guide && <GuideLink guide={guide} />}
            </div>
            {intro && <p className="soft">{intro}</p>}
          </div>
          {actions && <div className="row">{actions}</div>}
        </header>
        {children}
      </main>
    </TermPage>
  );
}

/** A page without the menu, for the steps before the panel is ready. */
export function Flow({ title, intro, children }: { title: string; intro: string; children: ReactNode }) {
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
          <LanguageButton />
        </div>
        <header>
          <h1>{title}</h1>
          <p className="soft">{intro}</p>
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
  if (!error) {
    return (
      <div className="loading" role="status">
        <span className="unseen">{t("loading")}</span>
      </div>
    );
  }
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

/** Shows something above the page. */
export function Sheet({ title, children, close }: { title: string; children: ReactNode; close: () => void }) {
  const { t } = useSpeech();
  const box = useRef<HTMLDialogElement>(null);
  const id = useId();
  useEffect(() => {
    const dialog = box.current;
    dialog?.showModal();
    return () => dialog?.close();
  }, []);
  return createPortal(
    <dialog ref={box} aria-labelledby={id} onClose={close}>
      <div className="stack">
        <h2 id={id}>{title}</h2>
        {children}
        <button type="button" className="button quiet" onClick={close}>
          {t("close")}
        </button>
      </div>
    </dialog>,
    document.body,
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
