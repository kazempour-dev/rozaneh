import { useCallback } from "react";

import { api, ask, list, type Schemas } from "../api/client";
import { useQuery } from "../api/query";
import { useSpeech } from "../i18n";
import { to } from "../route";
import { Card, CopyBox, QR, Waiting } from "../ui/parts";

/** The proxy links of one user, ready to pass on. */
export function TelegramLinks({ links }: { links: Schemas["TelegramLink"][] }) {
  const { t } = useSpeech();
  return (
    <ul className="lines">
      {links.map((l) => (
        <li key={l.name}>
          <details className="grow">
            <summary dir="auto">{l.name}</summary>
            <div className="stack">
              <CopyBox text={l.link} label={l.name} />
              <div className="row">
                <QR svg={l.qr} label={t("telegram.qr")} />
                <p className="soft grow">{t("telegram.qr.text")}</p>
              </div>
            </div>
          </details>
        </li>
      ))}
    </ul>
  );
}

/** Where the links of everybody are. */
export function TelegramUsers() {
  const { t } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/users")), []));
  return (
    <Card title={t("telegram.users")}>
      <p className="soft">{t("telegram.users.text")}</p>
      {!data && <Waiting error={error} retry={reload} />}
      <ul className="lines">
        {list(data).map((u) => (
          <li key={u.id}>
            <bdi className="grow">{u.nickname}</bdi>
            <a className="link" href={to("users", u.id)}>
              {t("telegram.open")}
              <span className="unseen">: {u.nickname}</span>
            </a>
          </li>
        ))}
      </ul>
      <div>
        <a className="button" href={to("users", "new")}>
          {t("user.add")}
        </a>
      </div>
    </Card>
  );
}
