import { useCallback, useState } from "react";

import { api, ask, list } from "../api/client";
import { useQuery } from "../api/query";
import { useSpeech } from "../i18n";
import { Card, Page, Waiting } from "../ui/parts";

const shown = 20;

/** What was changed, and by whom. */
export function LogPage() {
  const { t, date, known } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/audit")), []));
  const [all, setAll] = useState(false);
  const entries = list(data);
  return (
    <Page title={t("audit")} intro={t("audit.text")} guide="safety">
      <Card>
      {!data && <Waiting error={error} retry={reload} />}
      {data && entries.length === 0 && <p>{t("audit.none")}</p>}
      <table className="fold">
        <tbody>
          {(all ? entries : entries.slice(0, shown)).map((e, i) => (
            <tr key={`${e.at}-${i}`}>
              <td>{date(e.at, true)}</td>
              <td>
                {known("audit", e.action, "audit.other")} {e.subject && <bdi className="soft">{e.subject}</bdi>}
              </td>
              <td className="soft">
                <bdi>{e.actor}</bdi>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {!all && entries.length > shown && (
        <button type="button" className="button" onClick={() => setAll(true)}>
          {t("more", { n: entries.length - shown })}
        </button>
      )}
      </Card>
    </Page>
  );
}
