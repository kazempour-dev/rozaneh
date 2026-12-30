import { useSpeech } from "../i18n";
import { to } from "../route";
import { Card, LanguageButton, Page } from "../ui/parts";

const items = ["services", "health", "backup", "settings", "help"] as const;

/** The rest of the menu, on phones. */
export function MorePage() {
  const { t } = useSpeech();
  return (
    <Page title={t("menu.more")} actions={<LanguageButton />}>
      <Card>
        <ul className="lines">
          {items.map((item) => (
            <li key={item}>
              <a className="link" href={to(item)}>
                {t(`menu.${item}`)}
              </a>
            </li>
          ))}
        </ul>
      </Card>
    </Page>
  );
}
