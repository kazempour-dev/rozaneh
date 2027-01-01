import { useSpeech } from "../i18n";
import { to } from "../route";
import { Icon } from "../ui/icons";
import { LanguageButton, Page } from "../ui/parts";

const items = ["services", "health", "bot", "backup", "settings", "help"] as const;

/** The rest of the menu, on phones. */
export function MorePage() {
  const { t } = useSpeech();
  return (
    <Page title={t("menu.more")} actions={<LanguageButton />}>
      <ul className="stack">
        {items.map((item) => (
          <li key={item}>
            <a className="card tile" href={to(item)}>
              <Icon of={item} />
              <span>
                <strong>{t(`menu.${item}`)}</strong>
                <small>{t(`more.${item}`)}</small>
              </span>
            </a>
          </li>
        ))}
      </ul>
    </Page>
  );
}
