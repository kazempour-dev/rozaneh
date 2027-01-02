import { useCallback, useId, useState } from "react";

import { api, ask, type Hiding, list, Refusal, type Schemas } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Act, Choice, Form, Secret } from "../ui/form";
import { Ask, Card, Page, Waiting } from "../ui/parts";
import { explain, useNotices } from "../ui/notices";
import { Steps, type StepState } from "../ui/progress";
import { Words } from "../ui/terms";
import { CheckField } from "./settings-editor";

/** Whose domain is meant: that of a server in Iran, or of the server abroad without one. */
const of = (edge?: string) => ({ params: { query: edge ? { edge } : {} } });

export function HidePage({ edge }: { edge?: string }) {
  const { t } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/hiding", of(edge))), [edge]), { pause: 2500 });
  const [again, setAgain] = useState(false);
  const hidden = data?.domain && !data.running && !data.error;
  return (
    <Page back={edge ? ["tunnels"] : undefined} title={t(edge ? "hide.edge" : "hide")} intro={t(edge ? "hide.edge.text" : "hide.text")} guide="hiding">
      {!data ? (
        <Waiting error={error} retry={reload} />
      ) : (
        <div className="columns">
          <div className="stack wide">
            {(data.running || data.error) && <Progress state={data} edge={edge} />}
            {hidden && !again && <Hidden state={data} edge={edge} reload={reload} change={() => setAgain(true)} />}
            {!data.running && (!hidden || again) && (
              <HideForm
                edge={edge}
                done={async () => {
                  setAgain(false);
                  await reload();
                }}
              />
            )}
          </div>
          <Which hiddenOnly={data.hiddenOnly} edge={edge} />
        </div>
      )}
    </Page>
  );
}

function HideForm({ edge, done }: { edge?: string; done: () => Promise<void> }) {
  const { t } = useSpeech();
  const id = useId();
  const [byHand, setByHand] = useState(false);
  const [domain, setDomain] = useState("");
  const [token, setToken] = useState("");
  const [ranges, setRanges] = useState("");
  const [only, setOnly] = useState(true);
  const submit = async () => {
    const body = byHand ? { domain, ranges: ranges.split(/[\s,]+/).filter(Boolean) } : { domain, token };
    const hiddenOnly = edge ? only : undefined;
    await ask(api.POST("/hiding", { ...of(edge), body: { ...body, hiddenOnly } }));
    await done();
  };
  return (
    <Form submit={submit} className="stack wide">
      {(busy) => (
        <>
          <div className="note">
            <p>
              <Words k="hide.cdnSees" />
            </p>
            {edge && <p>{t("hide.edge.shutdown")}</p>}
          </div>
          <fieldset>
            <legend>{t("hide.which")}</legend>
            <div className="choices">
              <Choice name={id} checked={!byHand} onChange={() => setByHand(false)} title={t("hide.cloudflare")} text={t("hide.cloudflare.text")} />
              <Choice name={id} checked={byHand} onChange={() => setByHand(true)} title={t("hide.other")} text={t("hide.other.text")} />
            </div>
          </fieldset>
          <div className="field">
            <label htmlFor={`${id}-domain`}>{t("domain")}</label>
            <input id={`${id}-domain`} className="input" dir="ltr" required spellCheck={false} placeholder="cdn.example.com" aria-describedby={`${id}-domain-help`} value={domain} onChange={(e) => setDomain(e.target.value)} />
            <p className="help" id={`${id}-domain-help`}>
              <Words k="hide.domain.help" />
            </p>
          </div>
          {byHand ? (
            <>
              <details open>
                <summary>{t("hide.other.how")}</summary>
                <ol className="text">
                  <li>{t("hide.other.1")}</li>
                  <li>{t("hide.other.2")}</li>
                  <li>{t("hide.other.3")}</li>
                  <li>{t("hide.other.4")}</li>
                </ol>
              </details>
              <div className="field">
                <label htmlFor={`${id}-ranges`}>{t("hide.ranges")}</label>
                <textarea id={`${id}-ranges`} dir="ltr" rows={5} required spellCheck={false} placeholder={"192.0.2.0/24\n2001:db8::/32"} aria-describedby={`${id}-ranges-help`} value={ranges} onChange={(e) => setRanges(e.target.value)} />
                <p className="help" id={`${id}-ranges-help`}>
                  {t("hide.ranges.help")}
                </p>
              </div>
            </>
          ) : (
            <>
              <div className="field">
                <label htmlFor={`${id}-token`}>{t("hide.token")}</label>
                <Secret id={`${id}-token`} required={!edge} autoComplete="off" aria-describedby={`${id}-token-help`} value={token} onChange={setToken} />
                <p className="help" id={`${id}-token-help`}>
                  <Words k="hide.token.help" /> {edge && t("hide.edge.token")}
                </p>
              </div>
              <details>
                <summary>{t("hide.token.where")}</summary>
                <ol className="text">
                  <li>
                    {t("hide.token.1")}{" "}
                    <a href="https://dash.cloudflare.com/profile/api-tokens" target="_blank" rel="noreferrer noopener">
                      dash.cloudflare.com
                    </a>
                  </li>
                  <li>{t("hide.token.2")}</li>
                  <li>{t("hide.token.3")}</li>
                  <li>{t("hide.token.4")}</li>
                </ol>
              </details>
              <p className="note">{t("hide.mode")}</p>
            </>
          )}
          {edge && <CheckField label="hide.edge.only" help="hide.edge.only.help" checked={only} suggested set={setOnly} />}
          <button type="submit" className="button main big" disabled={busy}>
            {t(edge ? "hide.edge" : "hide")}
          </button>
        </>
      )}
    </Form>
  );
}

const order = ["record", "certificate", "services", "route"] as const;

function Progress({ state, edge }: { state: Hiding; edge?: string }) {
  const { t, known } = useSpeech();
  const at = order.findIndex((s) => s === state.step);
  const look = (i: number): StepState => (i < at ? "done" : i > at ? "waiting" : state.running ? "running" : "failed");
  return (
    <Card title={t(state.running ? "hide.running" : "hide.failed")}>
      <Steps steps={order.map((s, i) => ({ name: `hide.step.${s}`, state: look(i) }))} />
      {state.running && <p className="help">{t("hide.running.text")}</p>}
      {state.error && (
        <div className="note bad" role="alert">
          <p>{explain(new Refusal(state.error.code, state.error.detail), known)}</p>
          <details>
            <summary>{t("problems")}</summary>
            <code className="ltr">{state.error.detail}</code>
          </details>
          {state.domain && <Act run={() => ask(api.POST("/hiding/check", of(edge)))}>{t("hide.check")}</Act>}
        </div>
      )}
    </Card>
  );
}

function Hidden({ state, edge, reload, change }: { state: Hiding; edge?: string; reload: () => Promise<void>; change: () => void }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const [leaks, setLeaks] = useState<Schemas["Leak"][]>();
  const [stopping, setStopping] = useState(false);
  const [asking, setAsking] = useState<boolean>();
  const setOnly = async (hiddenOnly: boolean) => {
    if (edge) {
      const known = list(await ask(api.GET("/edges"))).find((e) => e.id === edge);
      if (known) await ask(api.PUT("/edges/{id}", { params: { path: { id: edge } }, body: { name: known.name, reverse: known.reverse, hiddenOnly } }));
      say("saved");
      return reload();
    }
    const { services, ports, realityTarget, weights, shutdownRate, directLinks } = await ask(api.GET("/settings"));
    await ask(api.PUT("/settings", { body: { services, ports, realityTarget, weights, shutdownRate, directLinks, hiddenOnly } }));
    say("saved");
    await reload();
  };
  return (
    <>
      <Card title={t("hide.is")}>
        <p>
          <code className="ltr">{state.domain}</code>
        </p>
        <p>{t("hide.is.text")}</p>
        {edge && !state.hiddenOnly && <p className="note bad">{t("hide.edge.stillSeen")}</p>}
        {state.without > 0 && (
          <p className="note">
            {t("hide.without", { n: state.without })} <a href={to("users", "bundles")}>{t("bundles")}</a>
          </p>
        )}
        <CheckField label="hiddenOnly" help={edge ? "hiddenOnly.edge.help" : "hiddenOnly.help"} checked={state.hiddenOnly} set={setAsking} />
        <div className="row">
          <Act run={() => ask(api.POST("/hiding/check", of(edge))).then(reload)}>{t("hide.check")}</Act>
          {!state.manual && <Act run={async () => setLeaks(list(await ask(api.GET("/hiding/leaks", of(edge)))))}>{t("leaks")}</Act>}
          <button type="button" className="button" onClick={change}>
            {t("hide.change")}
          </button>
          <button type="button" className="button danger" onClick={() => setStopping(true)}>
            {t("hide.stop")}
          </button>
        </div>
        {leaks && (
          <div className={leaks.length > 0 ? "note bad" : "note"} role="status">
            <p>{t(leaks.length > 0 ? "leaks.found" : "leaks.none")}</p>
            <ul>
              {leaks.map((l) => (
                <li key={l.type + l.name}>
                  <code className="ltr">
                    {l.type} {l.name}
                  </code>
                </li>
              ))}
            </ul>
          </div>
        )}
        <p className="help">{t("hide.old")}</p>
      </Card>
      {asking !== undefined && (
        <Ask title={t(asking ? "hiddenOnly.on.ask" : "hiddenOnly.off.ask")} yes={asking ? "turnOn" : "turnOff"} danger={asking} close={() => setAsking(undefined)} run={() => setOnly(asking)}>
          <p>{t(!asking ? "hiddenOnly.off.text" : edge ? "hiddenOnly.edge.on.text" : "hiddenOnly.on.text")}</p>
        </Ask>
      )}
      {stopping && (
        <Ask
          title={t("hide.stop.ask")}
          yes="hide.stop"
          danger
          close={() => setStopping(false)}
          run={async () => {
            await ask(api.DELETE("/hiding", of(edge)));
            await reload();
          }}
        >
          <p>{t(edge ? "hide.edge.stop.text" : "hide.stop.text")}</p>
        </Ask>
      )}
    </>
  );
}

const rows: [string, boolean][] = [
  ["VLESS XHTTP", true],
  ["Trojan WebSocket", true],
  ["VLESS REALITY", false],
  ["Hysteria 2, AmneziaWG", false],
  ["OpenVPN, OpenConnect", false],
];

function Which({ hiddenOnly, edge }: { hiddenOnly: boolean; edge?: string }) {
  const { t } = useSpeech();
  const word = (hidden: boolean): Key => (hidden ? "hide.hidden" : hiddenOnly ? "service.closed" : "hide.seen");
  return (
    <div className="stack">
      <Card title={t("hide.services")}>
        <ul className="lines">
          {rows.map(([name, hidden]) => (
            <li key={name}>
              <span className="ltr">{name}</span>
              <strong className={hidden ? "good" : hiddenOnly ? "soft" : "bad"}>{t(word(hidden))}</strong>
            </li>
          ))}
          {!edge && (
            <li>
              <span>{t("service.dns")}</span>
              <strong className={hiddenOnly ? "soft" : "bad"}>{t(word(false))}</strong>
            </li>
          )}
        </ul>
      </Card>
      <div className="note">
        <p>{t(edge ? "hide.edge.second" : "hide.second")}</p>
        <a href={to("help", "hiding")}>{t("guide.open")}</a>
      </div>
    </div>
  );
}
