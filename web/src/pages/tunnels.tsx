import { useCallback, useId, useState } from "react";

import { api, ask, type Edge, list } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Form } from "../ui/form";
import { Ask, Card, Page, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { Words } from "../ui/terms";
import { CheckField, SettingsEditor } from "./settings-editor";
import { TestOf, UpdateOf } from "./edge-orders";
import { TunnelsOf } from "./tunnel-choice";

/** Every tunnel of Rozaneh, in the usual order. */
const kinds = ["gost", "gost-ws", "rathole", "backpack", "hysteria2", "dns"] as const;

export function TunnelsPage() {
  const { t } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/edges")), []), 5000);
  return (
    <Page
      title={t("menu.tunnels")}
      intro={t("tunnels.text")}
      guide="iran-server"
      actions={
        <a className="button main" href={to("join")}>
          {t("join")}
        </a>
      }
    >
      {!data && <Waiting error={error} retry={reload} />}
      {data && list(data).length === 0 && (
        <Card>
          <div className="empty">
            <h2>{t("tunnels.empty")}</h2>
            <p className="soft">{t("tunnels.empty.text")}</p>
            <a className="button main" href={to("join")}>
              {t("join")}
            </a>
          </div>
        </Card>
      )}
      {list(data).length > 0 && <Relayed />}
      {list(data).length > 0 && <OnlyIran />}
      {list(data).map((e) => (
        <EdgeCard key={e.id} edge={e} reload={reload} />
      ))}
      <Card title={t("tunnels.kinds")}>
        <dl className="stack">
          {kinds.map((kind) => (
            <div key={kind}>
              <dt>
                <strong dir="auto">{t(`path.${kind}`)}</strong>
              </dt>
              <dd className="soft">
                <Words k={`path.${kind}.text`} />
              </dd>
            </div>
          ))}
        </dl>
      </Card>
    </Page>
  );
}

/** Whether the links of all users lead through Iran only. */
function OnlyIran() {
  const { t } = useSpeech();
  return (
    <Card title={t("onlyIran.title")}>
      <SettingsEditor>
        {({ draft, change }) => <CheckField label="onlyIran" help="onlyIran.help" checked={!draft.directLinks} suggested set={(only) => change({ directLinks: !only })} />}
      </SettingsEditor>
    </Card>
  );
}

/** How many people come through a server in Iran now. */
function Relayed() {
  const { t } = useSpeech();
  const { data } = useQuery(useCallback(() => ask(api.GET("/users")), []), 10000);
  if (!data) return null;
  const users = list(data).filter((u) => u.relayed > 0);
  return <p role="status">{t("edge.now", { users: users.length, n: users.reduce((sum, u) => sum + u.relayed, 0) })}</p>;
}

function EdgeCard({ edge, reload }: { edge: Edge; reload: () => Promise<void> }) {
  const { t, date } = useSpeech();
  const { say } = useNotices();
  const id = useId();
  const [applied, setApplied] = useState(0);
  const [editing, setEditing] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [name, setName] = useState(edge.name);
  const [reverse, setReverse] = useState(edge.reverse);
  const params = { path: { id: edge.id } };
  return (
    <Card>
      <div className="row spread">
        <h2>{edge.name}</h2>
        <strong className={edge.online ? "good" : "bad"}>{t(edge.online ? "edge.online" : "edge.away")}</strong>
      </div>
      <p className="soft small">
        <code className="ltr">{edge.address}</code>
        {" · "}
        {t("edge.version", { version: edge.version || "-" })}
        {!edge.online && ` · ${t("edge.seen", { when: date(edge.lastSeen, true) })}`}
      </p>
      {edge.domain && (
        <p>
          {t(edge.hiddenOnly ? "edge.domain.only" : "edge.domain")} <code className="ltr">{edge.domain}</code>
        </p>
      )}
      {edge.domain && !edge.hiddenOnly && (
        <p className="note bad">
          {t("hide.edge.stillSeen")} <a href={to("hide", edge.id)}>{t("edge.domain.manage")}</a>
        </p>
      )}
      {!edge.online && <p>{t("edge.away.text")}</p>}
      {edge.online && !edge.counts && <p className="bad">{t("edge.counts")}</p>}
      <UpdateOf edge={edge} reload={reload} />
      <Paths edge={edge} />
      {edge.problem && (
        <details>
          <summary>{t("problems")}</summary>
          <code className="ltr">{edge.problem}</code>
        </details>
      )}
      <TestOf edge={edge} reload={reload} applied={() => setApplied(applied + 1)} />
      <TunnelsOf edge={edge} reload={reload} key={`${edge.manual}-${applied}`} />
      {editing ? (
        <Form
          submit={async () => {
            await ask(api.PUT("/edges/{id}", { params, body: { name, reverse } }));
            say("saved");
            setEditing(false);
            await reload();
          }}
        >
          {(busy) => (
            <>
              <div className="field">
                <label htmlFor={id}>{t("edge.name")}</label>
                <input id={id} className="input" dir="auto" required maxLength={40} value={name} onChange={(e) => setName(e.target.value)} />
                <p className="help">{t("edge.name.help")}</p>
              </div>
              {!edge.manual && <CheckField label="edge.reverse" help="edge.reverse.help" checked={reverse} set={setReverse} />}
              <div className="row">
                <button type="submit" className="button main" disabled={busy}>
                  {t("save")}
                </button>
                <button type="button" className="button quiet" onClick={() => setEditing(false)}>
                  {t("cancel")}
                </button>
              </div>
            </>
          )}
        </Form>
      ) : (
        <div className="row">
          <button type="button" className="button" onClick={() => setEditing(true)}>
            {t("edit")}
          </button>
          <a className="button" href={to("hide", edge.id)}>
            {t(edge.domain ? "edge.domain.manage" : "hide.edge")}
          </a>
          <button type="button" className="button danger" onClick={() => setRemoving(true)}>
            {t("edge.remove")}
          </button>
        </div>
      )}
      {removing && (
        <Ask
          title={t("edge.remove.ask", { name: edge.name })}
          yes="edge.remove"
          danger
          close={() => setRemoving(false)}
          run={async () => {
            await ask(api.DELETE("/edges/{id}", { params }));
            await reload();
          }}
        >
          <p>{t("edge.remove.text")}</p>
        </Ask>
      )}
    </Card>
  );
}

/** All tunnels with what was measured. One that does not run says why, so that none is missing without a word. */
function Paths({ edge }: { edge: Edge }) {
  const { t, number } = useSpeech();
  const paths = list(edge.paths);
  const choices = list(edge.tunnels);
  const resting = kinds
    .filter((kind) => !paths.some((p) => p.id === kind))
    .map((kind) => {
      const choice = choices.find((c) => c.kind === kind);
      const why = !choice ? "path.missing.old" : !choice.on ? "path.missing.off" : kind === "dns" ? "path.missing.dns" : "path.missing.soon";
      return { kind, why } as const;
    });
  return (
    <>
      <table className="fold">
        <thead>
          <tr>
            <th>{t("path")}</th>
            <th>{t("user.state")}</th>
            <th>
              <Words k="delay" />
            </th>
            <th>
              <Words k="loss" />
            </th>
          </tr>
        </thead>
        <tbody>
          {paths.map((p) => (
            <tr key={p.id}>
              <td>
                <strong dir="auto">{t(`path.${p.id}` as Key)}</strong>
              </td>
              <td data-name={t("user.state")}>
                <strong className={p.state === "lit" || p.state === "ready" ? "good" : p.state === "weak" || p.state === "closed" ? "bad" : "soft"}>{t(`path.state.${p.state}`)}</strong>
              </td>
              <td data-name={t("delay.word")}>{p.state === "closed" || p.state === "unknown" ? t("none") : t("path.ms", { ms: number(p.rtt) })}</td>
              <td data-name={t("loss.word")}>{p.state === "unknown" ? t("none") : t("percent", { n: p.loss })}</td>
            </tr>
          ))}
          {resting.map(({ kind, why }) => (
            <tr key={kind}>
              <td>
                <strong dir="auto">{t(`path.${kind}`)}</strong>
              </td>
              <td colSpan={3} className="soft">
                {t(why)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <Causes paths={paths} />
    </>
  );
}

/** Estimates of what is wrong, each with one thing to do. */
export function Causes({ paths }: { paths: { id: string; cause?: string }[] }) {
  const { t } = useSpeech();
  const failing = paths.filter((p) => p.cause);
  if (failing.length === 0) return null;
  return (
    <div className="note">
      <strong>{t("cause.estimate")}</strong>
      <ul className="text">
        {failing.map((p) => (
          <li key={p.id}>
            <bdi>{t(`path.${p.id}` as Key)}</bdi>: <Words k={`cause.${p.cause}.text` as Key} /> {t(`cause.${p.cause}.do` as Key)}
          </li>
        ))}
      </ul>
    </div>
  );
}
