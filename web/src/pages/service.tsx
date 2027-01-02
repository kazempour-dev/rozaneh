import { useCallback, useId, useState } from "react";

import { api, type App, ask, list, type Schemas, type ServiceStatus } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Act, Form } from "../ui/form";
import { Ask, Card, CopyBox, Page, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { Words } from "../ui/terms";
import { ServiceWord } from "./overview";
import { ServiceSwitch } from "./services";
import { TelegramUsers } from "./telegram-links";
import { PortField, SettingsEditor, TargetField } from "./settings-editor";
import { serviceName } from "../ui/service";

const ports: Record<string, string[]> = {
  reality: ["reality"],
  xhttp: ["xhttp", "xhttp-hidden"],
  trojan: ["trojan", "trojan-hidden"],
  hysteria2: ["hysteria2"],
  amneziawg: ["amneziawg"],
  openconnect: ["openconnect"],
  shadowsocks: ["shadowsocks"],
  openvpn: ["openvpn-udp", "openvpn-tcp"],
  telegram: ["telegram"],
};

export function ServicePage({ id }: { id: string }) {
  const { t } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/overview")), []), 5000);
  const service = list(data?.services).find((s) => s.id === id);
  if (!service) {
    return (
      <Page title={t("menu.services")}>
        {data ? <p>{t("error.missing")}</p> : <Waiting error={error} retry={reload} />}
        <Back />
      </Page>
    );
  }
  return (
    <Page title={serviceName(t, service)} guide={id === "dns" ? "shutdown" : id === "telegram" ? "telegram" : "users"} actions={<Back />}>
      <Guide service={service} />
      <Card>
        <div className="row spread">
          <h2>{t("user.state")}</h2>
          <ServiceWord service={service} />
          <ServiceSwitch service={service} reload={reload} />
        </div>
        <p className="soft">
          <Words k={service.hidden ? "service.hidden" : service.closed ? "service.closed.text" : "service.exposed"} />
        </p>
      </Card>
      {id === "dns" && <DomainWizard changed={reload} />}
      {id === "telegram" && <TelegramUsers />}
      {(id === "openconnect" || id === "openvpn") && <Logins />}
      {ports[id] && (
        <Card title={t("menu.settings")}>
          <SettingsEditor>
            {(parts) => (
              <>
                {ports[id]?.map((name) => (
                  <PortField key={name} name={name} {...parts} />
                ))}
                {["reality", "xhttp", "telegram"].includes(id) && <TargetField {...parts} />}
              </>
            )}
          </SettingsEditor>
        </Card>
      )}
    </Page>
  );
}

/** The username of everybody, and the way to change it. */
function Logins() {
  const { t } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/users")), []));
  return (
    <Card title={t("logins")}>
      <p className="soft">{t("logins.text")}</p>
      {!data && <Waiting error={error} retry={reload} />}
      <ul className="lines">
        {list(data).map((u) => (
          <li key={u.id}>
            <bdi className="grow">{u.nickname}</bdi>
            <code className="ltr">{u.username}</code>
            <a className="link" href={to("users", u.id, "edit")}>
              {t("logins.change")}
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

function Back() {
  const { t } = useSpeech();
  return (
    <a className="link" href={to("services")}>
      {t("back.services")}
    </a>
  );
}

function Guide({ service }: { service: ServiceStatus }) {
  const { t } = useSpeech();
  const { data } = useQuery(useCallback(() => ask(api.GET("/apps")), []));
  const apps = list(data).filter((a) => list(a.services).includes(service.id));
  return (
    <Card>
      <ul className="guide">
        <li>
          <strong>{t("guide.good")}</strong>
          <span>
            <Words k={`about.${service.id}` as Key} />
          </span>
        </li>
        <li>
          <strong>{t("guide.app")}</strong>
          <Apps apps={apps} />
        </li>
        <li>
          <strong>{t("guide.give")}</strong>
          <span>{t(`give.${service.id}` as Key)}</span>
        </li>
      </ul>
    </Card>
  );
}

function Apps({ apps }: { apps: App[] }) {
  const { t } = useSpeech();
  return (
    <span>
      {apps.map((a, i) => (
        <span key={a.id}>
          {i > 0 && t("comma")}
          <a href={a.source} target="_blank" rel="noreferrer noopener">
            <bdi>{a.name}</bdi>
          </a>{" "}
          ({list(a.platforms).map((p) => t(`device.${p}` as Key)).join(t("comma"))})
        </span>
      ))}
    </span>
  );
}

type Check = Schemas["ResolverCheck"];
type DNSDomain = Schemas["DNSDomain"];

function DomainWizard({ changed }: { changed: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const id = useId();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/dns")), []));
  const [domain, setDomain] = useState("");
  const refresh = async () => {
    await reload();
    await changed();
  };
  if (!data) return <Waiting error={error} retry={reload} />;
  return (
    <>
      <Card title={t("dns.add")}>
        <p>
          <Words k="dns.what" />
        </p>
        <Form
          submit={async () => {
            await ask(api.POST("/dns", { body: { domain } }));
            setDomain("");
            say("dns.added");
            await refresh();
          }}
        >
          {(busy) => (
            <>
              <div className="field">
                <label htmlFor={id}>{t("dns.domain")}</label>
                <input id={id} className="input" dir="ltr" required spellCheck={false} placeholder="example.net" aria-describedby={`${id}-help`} value={domain} onChange={(e) => setDomain(e.target.value)} />
                <p className="help" id={`${id}-help`}>
                  <Words k="dns.domain.help" />
                </p>
              </div>
              <div>
                <button type="submit" className="button main" disabled={busy}>
                  {t("dns.next")}
                </button>
              </div>
            </>
          )}
        </Form>
      </Card>
      {list(data.domains).map((d) => (
        <DomainCard key={d.domain} domain={d} changed={refresh} />
      ))}
    </>
  );
}

function DomainCard({ domain: d, changed }: { domain: DNSDomain; changed: () => Promise<void> }) {
  const { t } = useSpeech();
  const [checks, setChecks] = useState<Check[]>();
  const [removing, setRemoving] = useState(false);
  const path = { params: { path: { domain: d.domain } } };
  const good = checks?.some((c) => c.data);
  return (
    <Card title={<bdi>{d.domain}</bdi>}>
      <p>{t("dns.records")}</p>
      <table className="fold">
        <thead>
          <tr>
            <th>{t("dns.type")}</th>
            <th>{t("dns.name")}</th>
            <th>{t("dns.value")}</th>
          </tr>
        </thead>
        <tbody>
          {list(d.records).map((r) => (
            <tr key={r.name + r.type}>
              <td data-name={t("dns.type")}>
                <code>{r.type}</code>
              </td>
              <td>
                <CopyBox text={r.name} label={t("dns.name")} />
              </td>
              <td>
                <CopyBox text={r.value} label={t("dns.value")} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="help">{t("dns.records.help")}</p>
      <div className="row">
        <Act run={async () => setChecks(list(await ask(api.POST("/dns/{domain}/check", path))))}>{t("dns.check")}</Act>
        <button type="button" className="button danger" onClick={() => setRemoving(true)}>
          {t("delete")}
          <span className="unseen">: {d.domain}</span>
        </button>
      </div>
      {checks && (
        <div role="status" className="stack">
          <p className={good ? "good" : "bad"}>
            <strong>{t(good ? "dns.good" : "dns.bad")}</strong>
          </p>
          <ul className="lines small">
            {checks.map((c) => (
              <li key={c.resolver}>
                <code className="ltr">{c.resolver}</code>
                <span>{t(c.data ? "dns.resolver.data" : c.address ? "dns.resolver.address" : "dns.resolver.none")}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
      {removing && (
        <Ask
          title={t("dns.remove.ask", { name: d.domain })}
          yes="delete"
          danger
          close={() => setRemoving(false)}
          run={async () => {
            await ask(api.DELETE("/dns/{domain}", path));
            await changed();
          }}
        >
          <p>{t("dns.remove.text")}</p>
        </Ask>
      )}
    </Card>
  );
}
