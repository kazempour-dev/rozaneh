import { useEffect, useId, useRef, useState } from "react";

import { list } from "../api/client";
import { useOverview, useUsers } from "../api/shared";
import { useSpeech } from "../i18n";
import { places } from "../places";
import { go, to } from "../route";
import { Icon } from "./icons";
import { serviceName } from "./service";

const shownAtOnce = 8;

/** Finds pages, services and users by a few letters. */
export function Finder() {
  const { t } = useSpeech();
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const listen = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.code !== "KeyK") return;
      e.preventDefault();
      if (!document.querySelector("dialog[open]")) setOpen(true);
    };
    addEventListener("keydown", listen);
    return () => removeEventListener("keydown", listen);
  }, []);
  return (
    <>
      <button type="button" className="find" aria-haspopup="dialog" onClick={() => setOpen(true)}>
        <Icon of="search" />
        <span>{t("find")}</span>
      </button>
      {open && <Box close={() => setOpen(false)} />}
    </>
  );
}

/** Persian text is often typed with Arabic letters, and with or without half spaces. */
function simple(text: string): string {
  return text.toLocaleLowerCase().replaceAll("ي", "ی").replaceAll("ك", "ک").replace(/[\u200c\s]+/g, "");
}

function Box({ close }: { close: () => void }) {
  const { t } = useSpeech();
  const id = useId();
  const box = useRef<HTMLDialogElement>(null);
  const [words, setWords] = useState("");
  const users = useUsers().data;
  const overview = useOverview().data;
  useEffect(() => {
    const dialog = box.current;
    dialog?.showModal();
    return () => dialog?.close();
  }, []);

  const wanted = simple(words);
  const all = [
    ...places.map((p) => ({ route: p.route, name: t(p.name), kind: t("find.page"), words: t(p.name) + t(p.find) })),
    ...list(overview?.services).map((s) => ({ route: ["services", s.id], name: serviceName(t, s), kind: t("find.service"), words: serviceName(t, s) })),
    ...list(users).map((u) => ({ route: ["users", u.id], name: u.nickname, kind: t("user"), words: u.nickname + u.username })),
  ];
  const found = (wanted ? all.filter((x) => simple(x.words).includes(wanted)) : all).slice(0, shownAtOnce);
  return (
    <dialog ref={box} className="finder" aria-label={t("find")} onClose={close} onClick={(e) => e.target === box.current && close()}>
      <form
        className="stack tight"
        onSubmit={(e) => {
          e.preventDefault();
          if (!found[0]) return;
          go(...found[0].route);
          close();
        }}
      >
        <label htmlFor={id} className="label">
          {t("find.label")}
        </label>
        <input id={id} className="input" type="search" dir="auto" autoComplete="off" value={words} onChange={(e) => setWords(e.target.value)} />
        <ul>
          {found.map((x) => (
            <li key={x.route.join("/")}>
              <a href={to(...x.route)} onClick={close}>
                <bdi>{x.name}</bdi>
                <small>{x.kind}</small>
              </a>
            </li>
          ))}
        </ul>
        <p role="status" className="soft small">
          {found.length === 0 && t("find.none")}
        </p>
        <button type="button" className="button quiet" onClick={close}>
          {t("close")}
        </button>
      </form>
    </dialog>
  );
}
