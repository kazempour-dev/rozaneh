import { useCallback, useId, useState } from "react";

import { api, ask } from "../api/client";
import { useQuery } from "../api/query";
import { useSpeech } from "../i18n";
import { Act, Form } from "../ui/form";
import { Ask, Card, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { Words } from "../ui/terms";

/** The address of the panel after its host changes. */
function at(host: string): string {
  const url = new URL(location.href);
  url.hostname = host.includes(":") ? `[${host}]` : host;
  url.hash = "";
  return url.href;
}

export function AddressCard() {
  const { t, date } = useSpeech();
  const { say } = useNotices();
  const id = useId();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/panel")), []));
  const settings = useQuery(useCallback(() => ask(api.GET("/settings")), []));
  const security = useQuery(useCallback(() => ask(api.GET("/security")), []));
  const [domain, setDomain] = useState("");
  const [asking, setAsking] = useState<"change" | "remove">();
  const [moved, setMoved] = useState<string>();
  if (!data) return <Card title={t("panel")}>{<Waiting error={error} retry={reload} />}</Card>;
  const keys = security.data?.passkeys?.length ?? 0;
  return (
    <Card title={t("panel")}>
      <p>
        <Words k={data.domain ? "panel.domain.has" : "panel.domain.none"} />
      </p>
      {data.domain && <code className="ltr">{data.domain}</code>}
      <p className={data.trusted ? "good" : "soft"}>{t(data.trusted ? "panel.trusted" : "panel.untrusted", { date: date(data.expires) })}</p>
      <details>
        <summary>{t("panel.fingerprint")}</summary>
        <p className="help">
          <Words k="panel.fingerprint.help" />
        </p>
        <code className="ltr long">{data.fingerprint}</code>
      </details>
      {moved && (
        <div className="note" role="status">
          <p>{t("panel.moved")}</p>
          <a className="button main" href={moved}>
            {t("panel.go")}
          </a>
        </div>
      )}
      <Form submit={async () => setAsking("change")}>
        {() => (
          <>
            <div className="field">
              <label htmlFor={id}>{t("panel.domain")}</label>
              <input id={id} className="input" dir="ltr" required spellCheck={false} placeholder="panel.example.com" aria-describedby={`${id}-help`} value={domain} onChange={(e) => setDomain(e.target.value)} />
              <p className="help" id={`${id}-help`}>
                <Words k="panel.domain.help" values={{ address: settings.data?.address ?? "" }} />
              </p>
            </div>
            <div className="row">
              <button type="submit" className="button">
                {t(data.domain ? "panel.domain.change" : "panel.domain.set")}
              </button>
              {data.domain && (
                <button type="button" className="button danger" onClick={() => setAsking("remove")}>
                  {t("panel.domain.remove")}
                </button>
              )}
              {!data.domain && !data.trusted && (
                <Act
                  run={async () => {
                    await ask(api.POST("/panel/certificate"));
                    say("panel.trusted.now");
                    await reload();
                  }}
                >
                  {t("panel.trust")}
                </Act>
              )}
            </div>
            {!data.domain && !data.trusted && <p className="help">{t("panel.trust.help")}</p>}
          </>
        )}
      </Form>
      {asking && (
        <Ask
          title={t(asking === "change" ? "panel.change.ask" : "panel.remove.ask")}
          yes={asking === "change" ? "panel.domain.set" : "panel.domain.remove"}
          danger={asking === "remove"}
          close={() => setAsking(undefined)}
          run={async () => {
            if (asking === "change") {
              await ask(api.PUT("/panel/domain", { body: { domain } }));
              setMoved(at(domain.trim().toLowerCase()));
            } else {
              await ask(api.DELETE("/panel/domain"));
              setMoved(at(settings.data?.address ?? ""));
            }
            await reload();
          }}
        >
          <p>{t("panel.change.text")}</p>
          {keys > 0 && <p className="note bad">{t("panel.change.passkeys", { n: keys })}</p>}
        </Ask>
      )}
    </Card>
  );
}
