import { useCallback, useState } from "react";

import { api, ask, type Edge, list, type Overview, type ServiceStatus } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Ask, Card, LanguageButton, Page, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { Words } from "../ui/terms";
import { type Look, Wall, Window } from "../ui/wall";

export function OverviewPage() {
  const { t } = useSpeech();
  const question = useCallback(() => ask(api.GET("/overview")), []);
  const { data, error, reload } = useQuery(question, 5000);
  const summary = data && summarise(data);
  return (
    <Page
      title={t(summary?.title ?? "menu.overview")}
      intro={summary && t(summary.text)}
      actions={
        <>
          <LanguageButton />
          <a className="button main" href={to("users", "new")}>
            {t("user.add")}
          </a>
        </>
      }
    >
      {data ? <Body data={data} reload={reload} /> : <Waiting error={error} retry={reload} />}
    </Page>
  );
}

const broken = (s: ServiceStatus) => s.on && !s.closed && !s.running && !s.needsDomain;

/** Says in one sentence how things are. */
export function summarise(data: Overview): { title: Key; text: Key } {
  const services = list(data.services);
  const edges = list(data.edges);
  const running = services.filter((s) => s.on && s.running);
  if (running.length === 0) return { title: "overview.down", text: "overview.down.text" };
  if (edges.some((e) => !e.online)) return { title: "overview.edgeAway", text: "overview.edgeAway.text" };
  if (edges.some((e) => !list(e.paths).some((p) => p.state === "lit" || p.state === "unknown"))) return { title: "overview.noPath", text: "overview.noPath.text" };
  if (services.some(broken)) return { title: "overview.up", text: "overview.someDown" };
  if (edges.some((e) => list(e.paths).some((p) => p.state === "weak" || p.state === "closed"))) return { title: "overview.up", text: "overview.weak" };
  return { title: "overview.up", text: edges.length > 0 ? "overview.up.edge" : "overview.up.text" };
}

function Body({ data, reload }: { data: Overview; reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const { attempt } = useNotices();
  const edges = list(data.edges);
  const problems = list(data.problems);
  return (
    <>
      {data.moved && (
        <div className="note" role="status">
          <h2>{t("moved")}</h2>
          <p>{t("moved.text", { from: data.moved.from, to: data.moved.to })}</p>
          <ul className="text">
            <li>{t("moved.links")}</li>
            <li>{t("moved.dns")}</li>
            <li>{t("moved.edges")}</li>
          </ul>
          <div>
            <button type="button" className="button" onClick={() => void attempt(async () => (await ask(api.DELETE("/panel/moved")), reload()))}>
              {t("moved.done")}
            </button>
          </div>
        </div>
      )}
      {data.update && (
        <div className="note row spread">
          <p>{t("update.available", { version: data.update })}</p>
          <a className="button" href={to("settings")}>
            {t("update.see")}
          </a>
        </div>
      )}
      {edges.length === 0 ? <OwnWall services={list(data.services)} /> : edges.map((e) => <EdgeWall key={e.id} edge={e} />)}
      <div className="columns state">
        <Card title={t("menu.services")}>
          <ul className="lines">
            {list(data.services).map((s) => (
              <li key={s.id}>
                <a href={to("services", s.id)} className="plain grow">
                  <strong dir="auto">{s.id === "dns" ? t("service.dns") : s.name}</strong>
                </a>
                <span className="soft small grow">{t("service.resistance", { level: t(`resistance.${s.resistance}` as Key) })}</span>
                <ServiceWord service={s} />
              </li>
            ))}
          </ul>
        </Card>
        <div className="stack wide">
          <Shutdown data={data} reload={reload} />
          <Card title={t("security")}>
            {data.passkeys > 0 ? (
              <p className="soft">{t("security.have", { n: data.passkeys })}</p>
            ) : (
              <p className="soft">
                <Words k={data.domain ? "security.none" : "security.noDomain"} />
              </p>
            )}
            <a className="button" href={to("settings")}>
              {t(data.passkeys > 0 ? "security.see" : data.domain ? "passkey.add" : "security.how")}
            </a>
          </Card>
        </div>
      </div>
      {problems.length > 0 && (
        <details className="card">
          <summary>{t("problems")}</summary>
          <p className="soft">{t("problems.text")}</p>
          {problems.map((p) => (
            <code key={p} className="ltr">
              {p}
            </code>
          ))}
        </details>
      )}
    </>
  );
}

export function serviceState(s: ServiceStatus): { key: Key; good: boolean } {
  if (!s.on) return { key: "off", good: false };
  if (s.closed) return { key: "service.closed", good: false };
  if (s.running) return { key: "on", good: true };
  return { key: s.needsDomain ? "service.needsDomain" : "service.broken", good: false };
}

export function ServiceWord({ service }: { service: ServiceStatus }) {
  const { t } = useSpeech();
  const { key, good } = serviceState(service);
  return <strong className={good ? "good" : key === "service.broken" ? "bad" : "soft"}>{t(key)}</strong>;
}

function OwnWall({ services }: { services: ServiceStatus[] }) {
  const { t } = useSpeech();
  return (
    <Wall title={t("wall.services")} action={<OpenWindow />} after={<p className="small">{t("wall.noView")}</p>}>
      {services
        .filter((s) => s.on)
        .map((s) => {
          const look: Look = s.busy ? "lit" : s.running ? "ready" : s.needsDomain || s.closed ? "waiting" : "closed";
          const state = s.running ? (s.busy ? "path.state.lit" : "service.ready") : serviceState(s).key;
          return <Window key={s.id} name={s.id === "dns" ? t("service.dns") : s.name} look={look} state={t(state)} detail={t(`good.${s.id}` as Key)} />;
        })}
    </Wall>
  );
}

function OpenWindow() {
  const { t } = useSpeech();
  return (
    <a className="button open" href={to("join")}>
      {t("wall.open")}
    </a>
  );
}

function EdgeWall({ edge }: { edge: Edge }) {
  const { t, number } = useSpeech();
  const paths = list(edge.paths);
  return (
    <Wall
      title={t("wall.paths", { name: edge.name })}
      action={<OpenWindow />}
      after={paths.some((p) => p.cause) ? <p className="small">{t("cause.estimate")}</p> : undefined}
    >
      {paths.length === 0 && <li>{t(edge.online ? "paths.testing" : "paths.away")}</li>}
      {paths.map((p) => (
        <Window
          key={p.id}
          name={t(`path.${p.id}` as Key)}
          look={p.state}
          state={t(`path.state.${p.state}`)}
          detail={
            p.cause ? t(`cause.${p.cause}` as Key) : p.state === "waiting" ? t("path.dns.detail") : p.state === "unknown" ? t("path.unknown.detail") : t("path.delay", { ms: number(p.rtt) })
          }
        />
      ))}
    </Wall>
  );
}

function Shutdown({ data, reload }: { data: Overview; reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const [asking, setAsking] = useState(false);
  const on = data.shutdown;
  return (
    <Card title={t("shutdown")} tone="warm">
      <p>
        <Words k={on ? "shutdown.isOn" : "shutdown.text"} />
      </p>
      {!data.dnsReady && (
        <p>
          {t("shutdown.noDomain")} <a href={to("services", "dns")}>{t("shutdown.prepare")}</a>
        </p>
      )}
      <p className="small">{t("kit.remind")}</p>
      <button type="button" className="button night" onClick={() => setAsking(true)}>
        {t(on ? "turnOff" : "turnOn")}
      </button>
      {asking && (
        <Ask
          title={t(on ? "shutdown.askOff" : "shutdown.askOn")}
          yes={on ? "turnOff" : "turnOn"}
          close={() => setAsking(false)}
          run={async () => {
            await ask(api.PUT("/shutdown", { body: { on: !on } }));
            say(on ? "shutdown.nowOff" : "shutdown.nowOn");
            await reload();
          }}
        >
          <p>{t(on ? "shutdown.askOff.text" : "shutdown.askOn.text")}</p>
        </Ask>
      )}
    </Card>
  );
}
