import { useCallback, useState } from "react";

import { api, ask, list, type Schemas } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { useSession } from "../session";
import { Act, Form, Switch } from "../ui/form";
import { Ask, Card, LanguageButton, Page, ThemeChoice, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { Words } from "../ui/terms";
import { AddressCard } from "./settings-address";
import { SecurityCard } from "./settings-security";
import { TokensCard } from "./settings-tokens";
import { NumberField, PortField, SettingsEditor, TargetField } from "./settings-editor";

export function SettingsPage() {
  const { t } = useSpeech();
  const change = useSession();
  return (
    <Page
      title={t("menu.settings")}
      guide="setup"
      actions={
        <Act
          run={async () => {
            await ask(api.DELETE("/session"));
            change({ signedIn: false, needsCode: false, ready: false, passkeys: false });
          }}
        >
          {t("signOut")}
        </Act>
      }
    >
      <div className="columns">
        <div className="stack wide">
          <AddressCard />
          <SecurityCard />
        </div>
        <div className="stack wide">
          <Card title={t("look")}>
            <div className="row spread">
              <span className="label">{t("language")}</span>
              <LanguageButton />
            </div>
            <ThemeChoice />
          </Card>
          <Updates />
          <TokensCard />
        </div>
      </div>
      <Advanced />
      <AuditCard />
    </Page>
  );
}

type Versions = Omit<Schemas["Versions"], "$schema">;

function Updates() {
  const { t } = useSpeech();
  const { say, attempt } = useNotices();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/versions")), []), 3000);
  const [asking, setAsking] = useState<"update" | "rollback">();
  if (!data) return <Card title={t("updates")}>{<Waiting error={error} retry={reload} />}</Card>;
  const busy = data.status.state === "downloading" || data.status.state === "switching";
  return (
    <Card title={t("updates")}>
      <p>{t("updates.now", { version: data.current })}</p>
      <UpdateState data={data} />
      {data.latest ? <p className="good">{t("update.available", { version: data.latest })}</p> : null}
      <div className="row">
        {data.latest && !busy && (
          <button type="button" className="button main" onClick={() => setAsking("update")}>
            {t("update.do")}
          </button>
        )}
        <Act
          disabled={busy}
          run={async () => {
            await ask(api.POST("/versions/check"));
            const { latest } = await ask(api.GET("/versions"));
            if (!latest) say("update.newest");
            await reload();
          }}
        >
          {t("update.check")}
        </Act>
        {data.previous && !busy && (
          <button type="button" className="button" onClick={() => setAsking("rollback")}>
            {t("update.back", { version: data.previous })}
          </button>
        )}
      </div>
      <div className="row spread">
        <span className="label">{t("update.auto")}</span>
        <Switch
          on={data.check}
          label={t("update.auto")}
          change={(on) =>
            void attempt(async () => {
              await ask(api.PUT("/versions/check", { body: { on } }));
              await reload();
            })
          }
        />
      </div>
      <p className="help">{t("update.auto.help")}</p>
      {asking && (
        <Ask
          title={asking === "update" ? t("update.ask", { version: data.latest ?? "" }) : t("update.back.ask", { version: data.previous ?? "" })}
          yes={asking === "update" ? "update.do" : "update.back.do"}
          close={() => setAsking(undefined)}
          run={async () => {
            await ask(asking === "update" ? api.POST("/versions/update", { body: { version: data.latest ?? "" } }) : api.POST("/versions/rollback"));
            await reload();
          }}
        >
          <p>{t(asking === "update" ? "update.ask.text" : "update.back.text")}</p>
        </Ask>
      )}
    </Card>
  );
}

function UpdateState({ data }: { data: Versions }) {
  const { t, known } = useSpeech();
  const { state, version, error } = data.status;
  if (state === "idle") return null;
  return (
    <div role="status">
      <p className={state === "failed" || state === "returned" ? "bad" : "soft"}>{t(`update.state.${state}` as Key, { version })}</p>
      {error && (
        <details>
          <summary>{t("problems")}</summary>
          <code className="ltr">{known("error", error, "error.internal")}</code>
          <code className="ltr">{error}</code>
        </details>
      )}
    </div>
  );
}

const kilobyte = 1024;

function Advanced() {
  const { t } = useSpeech();
  return (
    <details className="card">
      <summary>{t("advanced")}</summary>
      <p className="soft">{t("advanced.text")}</p>
      <SettingsEditor>
        {(parts) => {
          const { settings, draft, change } = parts;
          const weights = (part: Partial<typeof draft.weights>) => change({ weights: { ...draft.weights, ...part } });
          const best = settings.recommended.weights;
          return (
            <>
              <h3>{t("advanced.ports")}</h3>
              <p className="help">
                <Words k="advanced.ports.text" />
              </p>
              <div className="fields">
                {list(settings.order).map((name) => (
                  <PortField key={name} name={name} {...parts} />
                ))}
              </div>
              <h3>{t("advanced.reality")}</h3>
              <TargetField {...parts} />
              <h3>{t("advanced.scores")}</h3>
              <p className="help">
                <Words k="health.rule.text" />
              </p>
              <div className="fields">
                <NumberField label="weight.jitter" help="weight.jitter.help" min={0} max={100} step={0.1} value={draft.weights.jitter} suggested={best.jitter} set={(jitter) => weights({ jitter })} />
                <NumberField label="weight.loss" help="weight.loss.help" min={0} max={1000} step={0.1} value={draft.weights.loss} suggested={best.loss} set={(loss) => weights({ loss })} />
                <NumberField
                  label="weight.better"
                  help="weight.better.help"
                  min={0}
                  max={90}
                  value={Math.round(draft.weights.better * 100)}
                  suggested={Math.round(best.better * 100)}
                  set={(percent) => weights({ better: percent / 100 })}
                />
                <NumberField label="weight.rounds" help="weight.rounds.help" min={1} max={100} value={draft.weights.rounds} suggested={best.rounds} set={(rounds) => weights({ rounds })} />
              </div>
              <h3>{t("shutdown")}</h3>
              <NumberField
                label="rate"
                help="rate.help"
                min={1}
                max={100 * kilobyte}
                value={Math.round(draft.shutdownRate / kilobyte)}
                suggested={Math.round(settings.recommended.shutdownRate / kilobyte)}
                set={(n) => change({ shutdownRate: n * kilobyte })}
              />
            </>
          );
        }}
      </SettingsEditor>
    </details>
  );
}

const shown = 20;

function AuditCard() {
  const { t, date, known } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/audit")), []));
  const [all, setAll] = useState(false);
  const entries = list(data);
  return (
    <Card title={t("audit")}>
      <p className="soft">{t("audit.text")}</p>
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
  );
}

export function NameForm({ label, button, submit, first = "" }: { label: Key; button: Key; submit: (name: string) => Promise<unknown>; first?: string }) {
  const { t } = useSpeech();
  const [name, setName] = useState(first);
  return (
    <Form
      className="row"
      submit={async () => {
        await submit(name.trim());
        setName("");
      }}
    >
      {(busy) => (
        <>
          <label className="field grow">
            <span className="label">{t(label)}</span>
            <input className="input" dir="auto" required maxLength={40} value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <button type="submit" className="button end" disabled={busy || !name.trim()}>
            {t(button)}
          </button>
        </>
      )}
    </Form>
  );
}
