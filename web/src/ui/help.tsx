import { type ReactNode, useState } from "react";

import { type Key, useSpeech, type Values } from "../i18n";
import { useLook } from "../look";
import { Words } from "./terms";

/**
 * The explanation beside a setting. It waits behind a button, unless this browser shall
 * show all of them. The setting names its id in aria-describedby and is described either way.
 */
export function useHelp(id: string, label: Key, help: Key, values?: Values): { button: ReactNode; text: ReactNode } {
  const { t } = useSpeech();
  const full = useLook().help === "full";
  const [open, setOpen] = useState(false);
  const shown = full || open;
  return {
    button: !full && (
      <button type="button" className="ask why" aria-expanded={open} aria-controls={id} onClick={() => setOpen(!open)}>
        {t("why")} <span className="unseen">{t(label)}</span>
      </button>
    ),
    text: (
      <p className="help" id={id} hidden={!shown}>
        {/* A hidden text must not take the only explanation of a word away from the page. */}
        {shown ? <Words k={help} values={values} /> : t(help, values).replace(/\[\[(\w+)\]\]/g, (_, term: string) => t(`term.${term}` as Key))}
      </p>
    ),
  };
}

/** A group of choices with its explanation. */
export function Group({ id, label, help, children, hidden, disabled }: { id: string; label: Key; help: Key; children: ReactNode; hidden?: boolean; disabled?: boolean }) {
  const { t } = useSpeech();
  const { button, text } = useHelp(`${id}-help`, label, help);
  return (
    <fieldset className="group" hidden={hidden} disabled={disabled} aria-describedby={`${id}-help`}>
      <legend>{t(label)}</legend>
      <div className="beside">{button}</div>
      {text}
      <div className="stack tight">{children}</div>
    </fieldset>
  );
}
