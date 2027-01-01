import { useSpeech } from "../i18n";
import { to } from "../route";
import { Card, Page } from "../ui/parts";
import { Pick } from "./configs";
import { CheckField, SettingsEditor } from "./settings-editor";

const filters = ["none", "malware", "ads"] as const;

/** What does not go through the VPN, and what the server does not carry. */
export function TrafficPage() {
  const { t } = useSpeech();
  return (
    <Page
      title={t("traffic")}
      intro={t("traffic.text")}
      guide="users"
      actions={
        <a className="link" href={to("services")}>
          {t("back.services")}
        </a>
      }
    >
      <SettingsEditor>
        {({ draft, change }) => (
          <>
            <Card title={t("iranSites")}>
              <CheckField label="iranSites.direct" help="iranSites.direct.help" checked={!draft.iranByVPN} suggested set={(on) => change({ iranByVPN: on ? undefined : true })} />
              <p className="note">{t("iranSites.links")}</p>
            </Card>
            <Card title={t("torrents")}>
              <CheckField label="torrents.block" help="torrents.block.help" checked={!draft.torrents} suggested set={(on) => change({ torrents: on ? undefined : true })} />
            </Card>
            <Card title={t("nameFilter")}>
              <Pick
                label="nameFilter.what"
                help="nameFilter.help"
                value={draft.filter ?? "none"}
                values={filters}
                best="none"
                name={(v) => `nameFilter.${v}`}
                set={(v) => change({ filter: v === "none" ? undefined : v })}
              />
            </Card>
          </>
        )}
      </SettingsEditor>
    </Page>
  );
}
