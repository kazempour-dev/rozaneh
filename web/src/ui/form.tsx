import { type FormEvent, type InputHTMLAttributes, type ReactNode, useId, useRef, useState } from "react";

import { type Key, useSpeech } from "../i18n";
import { useNotices } from "./notices";
import { useHelp } from "./help";

interface FieldProps {
  label: Key;
  /** What it does, when to change it, and the recommended value. */
  help: Key;
  /** Set for settings that have a recommended value. */
  recommended?: { is: boolean; reset: () => void };
  children: (ids: { id: string; "aria-describedby": string }) => ReactNode;
}

export function Field({ label, help, recommended, children }: FieldProps) {
  const id = useId();
  const { t } = useSpeech();
  const { button, text } = useHelp(`${id}-help`, label, help);
  return (
    <div className="field">
      <div className="head">
        <label className="label" htmlFor={id}>
          {t(label)}
        </label>
        {button}
        <Recommended {...recommended} label={label} />
      </div>
      {children({ id, "aria-describedby": `${id}-help` })}
      {text}
    </div>
  );
}

export function Recommended({ is, reset, label }: { is?: boolean; reset?: () => void; label: Key }) {
  const { t } = useSpeech();
  if (is === undefined) return null;
  if (is) return <span className="tag">{t("recommended")}</span>;
  return (
    <button type="button" className="link small" onClick={reset}>
      {t("recommended.reset")}
      <span className="unseen">: {t(label)}</span>
    </button>
  );
}

export function Secret({ value, onChange, ...rest }: { value: string; onChange: (value: string) => void } & Omit<InputHTMLAttributes<HTMLInputElement>, "onChange" | "value">) {
  const { t } = useSpeech();
  const [shown, setShown] = useState(false);
  return (
    <div className="secret">
      <input {...rest} dir="ltr" type={shown ? "text" : "password"} value={value} onChange={(e) => onChange(e.target.value)} />
      <button type="button" aria-pressed={shown} onClick={() => setShown(!shown)}>
        {t(shown ? "secret.hide" : "secret.show")}
      </button>
    </div>
  );
}

export function Choice({ name, checked, onChange, title, text, multiple = false }: { name: string; checked: boolean; onChange: () => void; title: ReactNode; text?: ReactNode; multiple?: boolean }) {
  return (
    <label className="choice">
      <input type={multiple ? "checkbox" : "radio"} name={name} checked={checked} onChange={onChange} />
      <span>
        <strong>{title}</strong>
        {text && <small>{text}</small>}
      </span>
    </label>
  );
}

export function Switch({ on, change, label, disabled }: { on: boolean; change: (on: boolean) => void; label: string; disabled?: boolean }) {
  const { t } = useSpeech();
  return (
    <button type="button" role="switch" className="switch" aria-checked={on} aria-label={label} disabled={disabled} onClick={() => change(!on)}>
      <i aria-hidden="true" />
      <span>{t(on ? "on" : "off")}</span>
    </button>
  );
}

/** A form that waits for its step and shows what went wrong. */
export function Form({ submit, children, className = "stack" }: { submit: () => Promise<unknown>; children: (busy: boolean) => ReactNode; className?: string }) {
  const { attempt } = useNotices();
  const [busy, setBusy] = useState(false);
  const running = useRef(false);
  const run = async (event: FormEvent) => {
    event.preventDefault();
    event.stopPropagation();
    if (running.current) return;
    running.current = true;
    setBusy(true);
    await attempt(submit);
    running.current = false;
    setBusy(false);
  };
  return (
    <form className={className} onSubmit={(e) => void run(e)}>
      {children(busy)}
    </form>
  );
}

/** A button for a step that takes a moment. */
export function Act({ run, children, className = "button", disabled }: { run: () => Promise<unknown>; children: ReactNode; className?: string; disabled?: boolean }) {
  const { attempt } = useNotices();
  const [busy, setBusy] = useState(false);
  return (
    <button
      type="button"
      className={className}
      disabled={busy || disabled}
      onClick={() => {
        setBusy(true);
        void attempt(run).then(() => setBusy(false));
      }}
    >
      {children}
    </button>
  );
}

export function NumberInput({ value, set, ...rest }: { value: number; set: (n: number) => void } & Omit<InputHTMLAttributes<HTMLInputElement>, "value" | "onChange">) {
  return <input {...rest} className="input" dir="ltr" type="number" required value={Number.isNaN(value) ? "" : value} onChange={(e) => set(e.target.valueAsNumber)} />;
}
