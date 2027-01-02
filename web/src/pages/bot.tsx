import { useCallback, useState } from "react";

import { api, ask, type Bot, type BotInvitation, list } from "../api/client";
import { useQuery } from "../api/query";
import { type Language, useSpeech } from "../i18n";
import { to } from "../route";
import { Act, Field, Form, Secret } from "../ui/form";
import { Ask, Card, CopyBox, Page, QR, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { CheckField } from "./settings-editor";

const languages = ["fa", "en"] as const;

/** Connects a Telegram bot to the server, and chooses what it does. */
export function BotPage() {
  const { t } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/bot")), []), { pause: 4000 });
  return (
    <Page title={t("menu.bot")} intro={t("bot.text")} guide="bot">
      {!data && <Waiting error={error} retry={reload} />}
      {data && !data.on && <Connect reload={reload} />}
      {data?.on && (
        <div className="columns">
          <div className="stack wide">
            <State bot={data} reload={reload} />
            <Admins bot={data} reload={reload} />
          </div>
          <div className="stack wide">
            <Choices key={`${data.language}${data.alerts}${data.backups}`} bot={data} reload={reload} />
          </div>
        </div>
      )}
      <Card title={t("bot.privacy")}>
        <p>{t("bot.privacy.text")}</p>
      </Card>
    </Page>
  );
}

interface Props {
  bot: Bot;
  reload: () => Promise<void>;
}

function Connect({ reload }: { reload: () => Promise<void> }) {
  const { t, language } = useSpeech();
  const { say } = useNotices();
  const [token, setToken] = useState("");
  return (
    <Card title={t("bot.connect")}>
      <ol className="text">
        {([1, 2, 3, 4] as const).map((n) => (
          <li key={n}>{t(`bot.step.${n}`)}</li>
        ))}
      </ol>
      <div>
        <a className="button" href="https://t.me/BotFather" target="_blank" rel="noreferrer">
          {t("bot.father")}
        </a>
      </div>
      <Form
        submit={async () => {
          await ask(api.PUT("/bot", { body: { token: token.trim(), language } }));
          say("bot.connected");
          await reload();
        }}
      >
        {(busy) => (
          <>
            <Field label="bot.token" help="bot.token.help">
              {(ids) => <Secret {...ids} required maxLength={200} autoComplete="off" spellCheck={false} value={token} onChange={setToken} />}
            </Field>
            <div>
              <button type="submit" className="button main" disabled={busy || !token.trim()}>
                {t("bot.connect.do")}
              </button>
            </div>
          </>
        )}
      </Form>
    </Card>
  );
}

function State({ bot, reload }: Props) {
  const { t, known } = useSpeech();
  const [asking, setAsking] = useState(false);
  return (
    <Card title={t("bot.state")}>
      <p>
        <strong className={bot.problem ? "bad" : "good"}>{t(bot.problem ? "bot.broken" : "bot.works")}</strong>{" "}
        <a className="link" dir="ltr" href={`https://t.me/${bot.name}`} target="_blank" rel="noreferrer">
          @{bot.name}
        </a>
      </p>
      {bot.problem && (
        <p className="bad" role="alert">
          {known("error", bot.problem.code, "error.internal")}
        </p>
      )}
      <div>
        <button type="button" className="button danger" onClick={() => setAsking(true)}>
          {t("bot.disconnect")}
        </button>
      </div>
      {asking && (
        <Ask
          title={t("bot.disconnect.ask")}
          yes="bot.disconnect"
          danger
          close={() => setAsking(false)}
          run={async () => {
            await ask(api.DELETE("/bot"));
            await reload();
          }}
        >
          <p>{t("bot.disconnect.text")}</p>
        </Ask>
      )}
    </Card>
  );
}

function Admins({ bot, reload }: Props) {
  const { t, date } = useSpeech();
  const [invitation, setInvitation] = useState<BotInvitation>();
  const admins = list(bot.admins);
  return (
    <Card title={t("bot.admins")}>
      <p>{t(admins.length > 0 ? "bot.admins.text" : "bot.admins.none")}</p>
      <ul className="lines">
        {admins.map((a) => (
          <li key={a.id}>
            <bdi className="grow">{a.name}</bdi>
            <Act
              className="button danger"
              run={async () => {
                await ask(api.DELETE("/bot/admins/{id}", { params: { path: { id: a.id } } }));
                await reload();
              }}
            >
              {t("delete")}
              <span className="unseen">: {a.name}</span>
            </Act>
          </li>
        ))}
      </ul>
      <div>
        <Act className={admins.length > 0 ? "button" : "button main"} run={async () => setInvitation(await ask(api.POST("/bot/invitations")))}>
          {t("bot.invite")}
        </Act>
      </div>
      {invitation && (
        <div className="note">
          <p>{t("bot.invite.text", { time: date(invitation.expiresAt, true) })}</p>
          <div>
            <a className="button main" href={invitation.link} target="_blank" rel="noreferrer">
              {t("bot.invite.open")}
            </a>
          </div>
          <CopyBox text={invitation.link} label={t("bot.invite")} />
          <QR svg={invitation.qr} label={t("bot.invite")} />
        </div>
      )}
    </Card>
  );
}

function Choices({ bot, reload }: Props) {
  const { t, date } = useSpeech();
  const { say } = useNotices();
  const [language, setLanguage] = useState<Language>(bot.language === "en" ? "en" : "fa");
  const [alerts, setAlerts] = useState(bot.alerts);
  const [backups, setBackups] = useState(bot.backups);
  return (
    <Card title={t("bot.choices")}>
      <Form
        submit={async () => {
          await ask(api.PUT("/bot/settings", { body: { language, alerts, backups } }));
          say("saved");
          await reload();
        }}
      >
        {(busy) => (
          <>
            <CheckField label="bot.alerts" help="bot.alerts.help" checked={alerts} suggested set={setAlerts} />
            <CheckField label="bot.backups" help="bot.backups.help" checked={backups} suggested set={setBackups} />
            {backups && (
              <p className="note">
                {bot.sentAt ? t("bot.sentAt", { date: date(bot.sentAt, true) }) : t("bot.sentAt.never")}{" "}
                <a className="link" href={to("backup")}>
                  {t("bot.backups.plan")}
                </a>
              </p>
            )}
            <Field label="bot.language" help="bot.language.help">
              {(ids) => (
                <select {...ids} value={language} onChange={(e) => setLanguage(languages.find((l) => l === e.target.value) ?? "fa")}>
                  {languages.map((l) => (
                    <option key={l} value={l}>
                      {t(`language.${l}`)}
                    </option>
                  ))}
                </select>
              )}
            </Field>
            <div>
              <button type="submit" className="button main" disabled={busy}>
                {t("save")}
              </button>
            </div>
          </>
        )}
      </Form>
    </Card>
  );
}
