import { useState } from "react";

import { api, ask, type Edge, list } from "../api/client";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Act } from "../ui/form";
import { useNotices } from "../ui/notices";
import { Ask } from "../ui/parts";
import { Words } from "../ui/terms";

interface Props {
  edge: Edge;
  reload: () => Promise<void>;
}

const inProgress = new Set(["waiting", "downloading", "switching"]);

/** Brings a server in Iran to the version of this server. */
export function UpdateOf({ edge, reload }: Props) {
  const { t, number } = useSpeech();
  const [asking, setAsking] = useState(false);
  if (!edge.selects)
    return (
      <p className="note bad">
        {t("edge.old")} <a href={to("join")}>{t("edge.old.do")}</a>
      </p>
    );
  if (!edge.behind) return null;
  if (!edge.obeys)
    return (
      <p className="note">
        {t("edge.behind.last")} <a href={to("join")}>{t("edge.old.do")}</a>
      </p>
    );
  const update = edge.update;
  const busy = edge.online && update !== undefined && inProgress.has(update.state);
  return (
    <div className="note stack tight">
      <div role="status">
        {!update || update.state === "idle" || update.state === "done" ? (
          <p>{t("edge.behind")}</p>
        ) : (
          <p className={update.state === "failed" || update.state === "returned" ? "bad" : undefined}>
            {t(`update.state.${update.state}` as Key, { version: update.version })} {update.state === "downloading" && update.percent > 0 && t("percent", { n: number(update.percent) })}
          </p>
        )}
      </div>
      {update?.error && (
        <details>
          <summary>{t("problems")}</summary>
          <code className="ltr">{update.error}</code>
        </details>
      )}
      {!busy && (
        <div>
          <button type="button" className="button main" disabled={!edge.online} onClick={() => setAsking(true)}>
            {t("edge.update")}
          </button>
        </div>
      )}
      {asking && (
        <Ask
          title={t("edge.update.ask", { name: edge.name })}
          yes="edge.update"
          close={() => setAsking(false)}
          run={async () => {
            await ask(api.POST("/edges/{id}/update", { params: { path: { id: edge.id } } }));
            await reload();
          }}
        >
          <p>{t("edge.update.text")}</p>
        </Ask>
      )}
    </div>
  );
}

/** Measures every tunnel on request, and puts them in the order of the result. */
export function TestOf({ edge, reload, applied }: Props & { applied: () => void }) {
  const { t, number, date } = useSpeech();
  const { say } = useNotices();
  if (!edge.obeys) return null;
  const params = { path: { id: edge.id } };
  const test = edge.test;
  const running = test?.running === true && edge.online;
  const results = list(test?.results);
  const order = results.map((r) => r.id as string);
  const place = (kind: string) => (kind === "dns" ? order.length + 1 : order.includes(kind) ? order.indexOf(kind) : order.length);
  const speed = (bytes: number) => (bytes > 0 ? t("speed", { n: number((bytes * 8) / 1e6, { maximumSignificantDigits: 2 }) }) : t("none"));
  const apply = async () => {
    const tunnels = [...list(edge.tunnels)].sort((a, b) => place(a.kind) - place(b.kind));
    await ask(api.PUT("/edges/{id}/tunnels", { params, body: { tunnels } }));
    say("saved");
    applied();
    await reload();
  };
  return (
    <details>
      <summary>{t("test")}</summary>
      <div className="stack">
        <p className="help">{t("test.text")}</p>
        <div>
          <Act
            className="button main"
            disabled={running || !edge.online}
            run={async () => {
              await ask(api.POST("/edges/{id}/test", { params }));
              await reload();
            }}
          >
            {t("test.do")}
          </Act>
        </div>
        <p role="status" className="soft">
          {running ? t("test.running", { n: results.length }) : test && t("test.at", { when: date(test.at, true) })}
        </p>
        {results.length > 0 && (
          <table className="fold paths">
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
                <th>{t("test.down")}</th>
                <th>{t("test.up")}</th>
              </tr>
            </thead>
            <tbody>
              {results.map((r) => (
                <tr key={r.id}>
                  <td>
                    <strong dir="auto">{t(`path.${r.id}` as Key)}</strong>
                  </td>
                  <td data-name={t("user.state")}>
                    <strong className={r.alive ? "good" : "bad"}>{t(r.alive ? "test.open" : "path.state.closed")}</strong>
                  </td>
                  <td data-name={t("delay.word")}>{r.alive ? t("path.ms", { ms: number(r.rtt) }) : t("none")}</td>
                  <td data-name={t("loss.word")}>{t("percent", { n: r.loss })}</td>
                  <td data-name={t("test.down")}>{speed(r.down)}</td>
                  <td data-name={t("test.up")}>{speed(r.up)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {!running && results.some((r) => r.alive && r.id !== "dns") && (
          <>
            <div>
              <Act run={apply}>{t("test.apply")}</Act>
            </div>
            <p className="help">{t("test.apply.text")}</p>
          </>
        )}
      </div>
    </details>
  );
}
