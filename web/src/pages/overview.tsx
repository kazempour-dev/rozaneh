import { useCallback, useState } from "react";

import { api, ask, type Edge, list, type Overview, type ServiceStatus, type User } from "../api/client";
import { useQuery } from "../api/query";
import { useOverview, useUsers } from "../api/shared";
import { type Key, useSpeech } from "../i18n";
import { choose, useLook } from "../look";
import { to } from "../route";
import { Icon, type Picture } from "../ui/icons";
import { useNotices } from "../ui/notices";
import { Ask, Card, Page, Waiting } from "../ui/parts";
import { serviceName, serviceState } from "../ui/service";
import { Words } from "../ui/terms";
import { type Look, Wall, Window } from "../ui/wall";
import { endsSoon } from "./users";

export function OverviewPage() {
  const { t } = useSpeech();
  const { data, error, reload } = useOverview(5000);
  const users = useUsers(10000).data;
  const summary = data && summarise(data);
  return (
    <Page
      title={t(summary?.title ?? "menu.overview")}
      intro={summary && t(summary.text)}
      actions={
        <a className="button main" href={to("users", "new")}>
          <Icon of="add" />
          {t("user.add")}
        </a>
      }
    >
      {data ? <Body data={data} users={users} reload={reload} /> : <Waiting error={error} retry={reload} />}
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

interface BodyProps {
  data: Overview;
  users?: User[] | null;
  reload: () => Promise<void>;
}

function Body({ data, users, reload }: BodyProps) {
  const { t } = useSpeech();
  const edges = list(data.edges);
  const problems = list(data.problems);
  return (
    <>
      {data.moved && <Moved moved={data.moved} reload={reload} />}
      <Attention data={data} users={list(users)} />
      <Numbers data={data} users={users} />
      {edges.length === 0 ? <OwnWall services={list(data.services)} /> : edges.map((e) => <EdgeWall key={e.id} edge={e} />)}
      <div className="columns">
        <FirstSteps data={data} />
        <Shutdown data={data} reload={reload} />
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

function Moved({ moved, reload }: { moved: NonNullable<Overview["moved"]>; reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const { attempt } = useNotices();
  return (
    <div className="note" role="status">
      <h2>{t("moved")}</h2>
      <p>{t("moved.text", { from: moved.from, to: moved.to })}</p>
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
  );
}

/** What the owner should look at today, each with the page where it is done. */
function Attention({ data, users }: { data: Overview; users: User[] }) {
  const { t } = useSpeech();
  const [now] = useState(() => Date.now());
  const soon = users.filter((u) => endsSoon(u, now)).length;
  const ended = users.filter((u) => u.state === "expired" || u.state === "exhausted").length;
  const things: { key: string; text: string; do: Key; route: string[] }[] = [];
  if (data.update) things.push({ key: "update", text: t("update.available", { version: data.update }), do: "update.see", route: ["settings"] });
  for (const e of list(data.edges)) if (e.behind) things.push({ key: e.id, text: t("attention.edge", { name: e.name }), do: "update.see", route: ["tunnels"] });
  for (const s of list(data.services).filter(broken)) things.push({ key: s.id, text: t("attention.service", { name: serviceName(t, s) }), do: "attention.see", route: ["services", s.id] });
  if (soon > 0) things.push({ key: "soon", text: t("attention.soon", { n: soon }), do: "attention.users", route: ["users", "filter", "soon"] });
  if (ended > 0) things.push({ key: "ended", text: t("attention.ended", { n: ended }), do: "attention.users", route: ["users", "filter", "ended"] });
  if (things.length === 0) return null;
  return (
    <section className="note attention" aria-label={t("attention")}>
      <ul>
        {things.map((x) => (
          <li key={x.key}>
            <Icon of="alert" />
            <span className="grow">{x.text}</span>
            <a className="link" href={to(...x.route)}>
              {t(x.do)}
              <span className="unseen">: {x.text}</span>
            </a>
          </li>
        ))}
      </ul>
    </section>
  );
}

function Numbers({ data, users }: { data: Overview; users?: User[] | null }) {
  const { t, number, size } = useSpeech();
  const known = users !== undefined;
  const people = list(users);
  const sum = (of: (u: User) => number) => people.reduce((all, u) => all + of(u), 0);
  const services = list(data.services);
  const numbers: { icon: Picture; name: Key; value: string; more: string; route: string[] }[] = [
    {
      icon: "devices",
      name: "now.devices",
      value: known ? number(sum((u) => u.connected)) : t("none"),
      more: t("now.devices.more", { users: people.filter((u) => u.connected > 0).length, n: sum((u) => u.relayed) }),
      route: ["users"],
    },
    { icon: "users", name: "now.users", value: known ? number(people.filter((u) => u.state === "active").length) : t("none"), more: t("now.users.more", { n: people.length }), route: ["users"] },
    { icon: "renew", name: "now.used", value: known ? size(sum((u) => u.total)) : t("none"), more: t("now.used.more"), route: ["users"] },
    { icon: "services", name: "now.services", value: number(services.filter((s) => s.on && s.running).length), more: t("now.services.more", { n: services.length }), route: ["services"] },
  ];
  return (
    <ul className="numbers">
      {numbers.map((x) => (
        <li key={x.name}>
          <a className="card number" href={to(...x.route)}>
            <span className="badge">
              <Icon of={x.icon} />
            </span>
            <span>{t(x.name)}</span>
            <strong>{x.value}</strong>
            <small>{x.more}</small>
          </a>
        </li>
      ))}
    </ul>
  );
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
          return <Window key={s.id} name={serviceName(t, s)} look={look} state={t(state)} />;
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
      action={
        <a className="button open" href={to("tunnels")}>
          {t("wall.manage")}
        </a>
      }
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

/** What makes the server complete, with what is done already. */
function FirstSteps({ data }: { data: Overview }) {
  const { t } = useSpeech();
  const hidden = useLook().steps === "hidden";
  const backups = useQuery(useCallback(() => ask(api.GET("/backups")), []), { name: "backups" }).data;
  const steps: { id: "edge" | "dns" | "backup" | "passkey" | "domain"; done: boolean; route: string[] }[] = [
    { id: "edge", done: list(data.edges).length > 0, route: ["join"] },
    { id: "dns", done: data.dnsReady, route: ["services", "dns"] },
    { id: "backup", done: backups !== undefined && (backups.daily || list(backups.files).length > 0), route: ["backup"] },
    { id: data.domain ? "passkey" : "domain", done: data.passkeys > 0, route: ["settings", "security"] },
  ];
  const left = steps.filter((s) => !s.done).length;
  if (hidden || left === 0) return <Helpers />;
  return (
    <Card title={t("steps")}>
      <p className="soft">{t("steps.text")}</p>
      <ol className="lines">
        {steps.map((s) => (
          <li key={s.id} className={s.done ? "todo done" : "todo"}>
            <span className="dot" aria-hidden="true">
              {s.done && <Icon of="done" />}
            </span>
            <div className="grow">
              <strong>{t(`steps.${s.id}`)}</strong>
              <p className="soft small">{t(`steps.${s.id}.text`)}</p>
            </div>
            {s.done ? (
              <span className="good">{t("steps.done")}</span>
            ) : (
              <a className="button" href={to(...s.route)}>
                {t("steps.do")}
                <span className="unseen">: {t(`steps.${s.id}`)}</span>
              </a>
            )}
          </li>
        ))}
      </ol>
      <div>
        <button type="button" className="link small" onClick={() => choose("steps", "hidden")}>
          {t("steps.hide")}
        </button>
      </div>
    </Card>
  );
}

/** The guides that owners need most, once the first steps are behind them. */
function Helpers() {
  const { t } = useSpeech();
  const guides: [Key, string, Picture][] = [
    ["helpers.connect", "connect", "devices"],
    ["helpers.shutdown", "shutdown", "alert"],
    ["helpers.problems", "problems", "help"],
  ];
  return (
    <Card title={t("helpers")}>
      <ul className="lines">
        {guides.map(([name, guide, icon]) => (
          <li key={guide}>
            <a className="link" href={to("help", guide)}>
              <Icon of={icon} />
              {t(name)}
            </a>
          </li>
        ))}
      </ul>
    </Card>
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
