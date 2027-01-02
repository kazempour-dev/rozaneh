import { useCallback, useId, useState } from "react";

import { api, ask, type Schemas } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { choose, type Look, looks, useLook } from "../look";
import { useSession } from "../session";
import { Act, Choice, Switch } from "../ui/form";
import { Group } from "../ui/help";
import { useNotices } from "../ui/notices";
import { Ask, Card, Page, Waiting } from "../ui/parts";

export function SettingsPage() {
  const { t } = useSpeech();
  const change = useSession();
  return (
    <Page
      title={t("menu.settings")}
      intro={t("settings.text")}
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
      <div className="columns even">
        <LookCard />
        <Updates />
      </div>
    </Page>
  );
}

/** How the panel looks in this browser. */
function LookCard() {
  const { t, language, switchTo } = useSpeech();
  const id = useId();
  const look = useLook();
  const row = <K extends keyof Look>(name: K) => (
    <Group id={`${id}-${name}`} label={`look.${name}`} help={`look.${name}.help`}>
      <div className="chips">
        {looks[name].map((x) => (
          <Choice
            key={x}
            name={`${id}-${name}`}
            checked={look[name] === x}
            onChange={() => choose(name, x)}
            title={
              <>
                {name === "accent" && <i className={`swatch ${x}`} aria-hidden="true" />}
                {t(`look.${name}.${x}` as Key)}
              </>
            }
          />
        ))}
      </div>
    </Group>
  );
  return (
    <Card title={t("look")}>
      <p className="soft">{t("look.where")}</p>
      <fieldset>
        <legend>{t("language")}</legend>
        <div className="chips">
          {(["fa", "en"] as const).map((x) => (
            <Choice key={x} name={`${id}-language`} checked={language === x} onChange={() => switchTo(x)} title={<span lang={x}>{t(`language.${x}`)}</span>} />
          ))}
        </div>
      </fieldset>
      {row("theme")}
      {row("accent")}
      {row("text")}
      {row("help")}
      {row("steps")}
    </Card>
  );
}

type Versions = Omit<Schemas["Versions"], "$schema">;

function Updates() {
  const { t } = useSpeech();
  const { say, attempt } = useNotices();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/versions")), []), { pause: 3000 });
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
