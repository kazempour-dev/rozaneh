import { Marked } from "marked";
import { useMemo } from "react";

import { type Language, useSpeech } from "../i18n";
import { to } from "../route";
import { Card, Page } from "../ui/parts";

const files = import.meta.glob<string>("../../../docs/{en,fa}/*.md", { query: "?raw", import: "default", eager: true });
const pictures = import.meta.glob<string>("../../../docs/images/**/*.png", { query: "?url", import: "default", eager: true });

interface Guide {
  id: string;
  title: string;
  text: string;
}

/** The guides of the repository, in their order: "03-setup.md" becomes "setup". */
function guides(language: Language): Guide[] {
  return Object.keys(files)
    .filter((path) => path.includes(`/docs/${language}/`))
    .sort()
    .map((path) => {
      const text = files[path] ?? "";
      return { id: path.replace(/^.*\/\d+-(.*)\.md$/, "$1"), title: /^# (.*)$/m.exec(text)?.[1] ?? "", text };
    });
}

const marked = new Marked({
  renderer: {
    // Guides link to one another and to their pictures by file name.
    link({ href, tokens }) {
      const other = /^(?:\.\/)?\d+-(.*)\.md$/.exec(href);
      const text = this.parser.parseInline(tokens);
      return other?.[1] ? `<a href="${to("help", other[1])}">${text}</a>` : `<a href="${href}" target="_blank" rel="noreferrer noopener">${text}</a>`;
    },
    // A long command scrolls sideways, also with the keyboard.
    code({ text, lang }) {
      const safe = text.replaceAll("&", "&amp;").replaceAll("<", "&lt;");
      return `<pre class="${lang === "text" ? "output" : ""}" tabindex="0"><code>${safe}</code></pre>`;
    },
    // A phone gets the picture of a phone, because that of a wide screen cannot be read there.
    image({ href, text }) {
      const name = href.split("/").pop() ?? "";
      const wide = pictures[`../../../docs/images/${name}`] ?? "";
      const narrow = pictures[`../../../docs/images/phone/${name}`];
      const source = narrow ? `<source media="(max-width: 900px)" srcset="${narrow}">` : "";
      return `<picture>${source}<img src="${wide}" alt="${text}" loading="lazy"></picture>`;
    },
  },
});

export function HelpPage({ guide }: { guide?: string }) {
  const { t, language } = useSpeech();
  const all = useMemo(() => guides(language), [language]);
  const chosen = all.find((g) => g.id === guide);
  // The text comes from this repository, not from people who use the panel.
  const html = useMemo(() => (chosen ? (marked.parse(chosen.text.replace(/^# .*$/m, "")) as string) : ""), [chosen]);
  if (chosen) {
    return (
      <Page
        title={chosen.title}
        actions={
          <a className="link" href={to("help")}>
            {t("help.all")}
          </a>
        }
      >
        <article className="text" dangerouslySetInnerHTML={{ __html: html }} />
      </Page>
    );
  }
  return (
    <Page title={t("menu.help")} intro={t("help.text")}>
      <Card>
        <ol className="lines">
          {all.map((g) => (
            <li key={g.id}>
              <a className="link" href={to("help", g.id)}>
                {g.title}
              </a>
            </li>
          ))}
        </ol>
      </Card>
      <Card title={t("help.limits")}>
        <p>{t("help.limits.text")}</p>
      </Card>
    </Page>
  );
}
