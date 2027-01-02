import { useCallback, useId, useState } from "react";

import { api, ask, askFile, type Backups, list } from "../api/client";
import { useQuery } from "../api/query";
import { useBundles } from "../api/shared";
import { useSpeech } from "../i18n";
import { to } from "../route";
import { Act, Form, NumberInput, Secret } from "../ui/form";
import { Ask, Card, CopyBox, Page, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { useBundleName } from "./user-form";

export function BackupPage() {
  const { t } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/backups")), []));
  return (
    <Page title={t("menu.backup")} intro={t("backup.text")} guide="care">
      {!data ? (
        <Waiting error={error} retry={reload} />
      ) : (
        <div className="columns">
          <div className="stack wide">
            <Now reload={reload} />
            <Files data={data} />
          </div>
          <div className="stack wide">
            <Plan data={data} reload={reload} />
            <Outside />
          </div>
        </div>
      )}
      <Move />
      <Restore />
      <Import />
    </Page>
  );
}

function PasswordField({ value, change, label, help }: { value: string; change: (v: string) => void; label: "backup.password" | "backup.password.old" | "backup.password.keep"; help: "backup.password.help" | "backup.password.old.help" }) {
  const { t } = useSpeech();
  const id = useId();
  return (
    <div className="field">
      <label htmlFor={id}>{t(label)}</label>
      <Secret id={id} autoComplete="new-password" required={label !== "backup.password.keep"} aria-describedby={`${id}-help`} value={value} onChange={change} />
      <p className="help" id={`${id}-help`}>
        {t(help)}
      </p>
    </div>
  );
}

function Now({ reload }: { reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const [password, setPassword] = useState("");
  return (
    <Card title={t("backup.now")}>
      <Form
        submit={async () => {
          await ask(api.POST("/backups", { body: { password } }));
          setPassword("");
          say("backup.made");
          await reload();
        }}
      >
        {(busy) => (
          <>
            <PasswordField label="backup.password" help="backup.password.help" value={password} change={setPassword} />
            <div>
              <button type="submit" className="button main" disabled={busy}>
                {t("backup.make")}
              </button>
            </div>
          </>
        )}
      </Form>
    </Card>
  );
}

function Files({ data }: { data: Backups }) {
  const { t, date, size } = useSpeech();
  const files = list(data.files);
  return (
    <Card title={t("backup.files")}>
      {files.length === 0 ? (
        <p className="soft">{t("backup.files.none")}</p>
      ) : (
        <>
          <p>{t("backup.files.text")}</p>
          <ul className="lines">
            {files.map((f) => (
              <li key={f.name}>
                <span>
                  {date(f.at, true)} <span className="soft small">({size(f.size)})</span>
                </span>
                <a className="button" href={`api/files/backups/${encodeURIComponent(f.name)}`} download={f.name}>
                  {t("download")}
                  <span className="unseen">: {date(f.at, true)}</span>
                </a>
              </li>
            ))}
          </ul>
        </>
      )}
    </Card>
  );
}

/** Whether copies leave the server. */
function Outside() {
  const { t, date } = useSpeech();
  const { data } = useQuery(useCallback(() => ask(api.GET("/bot")), []));
  const on = data?.on && data.backups && list(data.admins).length > 0;
  return (
    <Card title={t("backup.outside")}>
      <p>{t(on ? "backup.outside.on" : "backup.outside.text")}</p>
      {on && data.sentAt && <p className="soft">{t("bot.sentAt", { date: date(data.sentAt, true) })}</p>}
      <div>
        <a className="button" href={to("bot")}>
          {t("backup.outside.open")}
        </a>
      </div>
    </Card>
  );
}

function Plan({ data, reload }: { data: Backups; reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const id = useId();
  const [daily, setDaily] = useState(data.daily);
  const [keep, setKeep] = useState(data.keep);
  const [password, setPassword] = useState("");
  return (
    <Card title={t("backup.plan")}>
      <Form
        submit={async () => {
          await ask(api.PUT("/backups/plan", { body: { daily, keep, password: password || undefined } }));
          setPassword("");
          say("saved");
          await reload();
        }}
      >
        {(busy) => (
          <>
            <div className="field">
              <label className="check">
                <input type="checkbox" checked={daily} onChange={(e) => setDaily(e.target.checked)} />
                {t("backup.daily")}
              </label>
              <p className="help">{t("backup.daily.help")}</p>
            </div>
            <div className="field">
              <label htmlFor={id}>{t("backup.keep")}</label>
              <NumberInput id={id} min={1} max={90} value={keep} set={setKeep} />
              <p className="help">{t("backup.keep.help")}</p>
            </div>
            {daily && <PasswordField label={data.protected ? "backup.password.keep" : "backup.password"} help="backup.password.help" value={password} change={setPassword} />}
            <div>
              <button type="submit" className="button" disabled={busy}>
                {t("save")}
              </button>
            </div>
          </>
        )}
      </Form>
    </Card>
  );
}

function Move() {
  const { t } = useSpeech();
  return (
    <Card title={t("move")} tone="warm">
      <p>{t("move.text")}</p>
      <ol className="text">
        <li>{t("move.1")}</li>
        <li>{t("move.2")}</li>
        <li>{t("move.3")}</li>
      </ol>
      <CopyBox text="sudo bash install.sh --restore /root/rozaneh.backup" label={t("move")} />
      <h3>{t("move.changes")}</h3>
      <ul className="text">
        <li>{t("moved.links")}</li>
        <li>{t("moved.dns")}</li>
        <li>{t("moved.edges")}</li>
        <li>{t("move.panel")}</li>
      </ul>
      <a href={to("help", "care")}>{t("guide.open")}</a>
    </Card>
  );
}

function FileField({ change, accept, label }: { change: (file?: File) => void; accept?: string; label: "restore.file" | "import.file" }) {
  const { t } = useSpeech();
  const id = useId();
  return (
    <div className="field">
      <label htmlFor={id}>{t(label)}</label>
      <input id={id} className="input" type="file" required accept={accept} onChange={(e) => change(e.target.files?.[0])} />
    </div>
  );
}

function Restore() {
  const { t } = useSpeech();
  const { say } = useNotices();
  const [file, setFile] = useState<File>();
  const [password, setPassword] = useState("");
  const [asking, setAsking] = useState(false);
  return (
    <Card title={t("restore")}>
      <p>{t("restore.text")}</p>
      <Form submit={async () => setAsking(true)}>
        {() => (
          <>
            <FileField label="restore.file" change={setFile} />
            <PasswordField label="backup.password.old" help="backup.password.old.help" value={password} change={setPassword} />
            <div>
              <button type="submit" className="button danger">
                {t("restore")}
              </button>
            </div>
          </>
        )}
      </Form>
      {asking && (
        <Ask
          title={t("restore.ask")}
          yes="restore"
          danger
          close={() => setAsking(false)}
          run={async () => {
            await askFile("/files/restore", { method: "POST", body: file, headers: { "X-Password": password } });
            say("restore.done");
            setTimeout(() => location.reload(), 6000);
          }}
        >
          <p>{t("restore.ask.text")}</p>
        </Ask>
      )}
    </Card>
  );
}

interface Found {
  id: string;
  users: { name: string; quota: number; used: number; expires: string; newPassword: boolean }[] | null;
}

function Import() {
  const { t, size, date } = useSpeech();
  const { say } = useNotices();
  const id = useId();
  const nameOf = useBundleName();
  const { data: bundles } = useBundles();
  const [file, setFile] = useState<File>();
  const [found, setFound] = useState<Found>();
  const [bundle, setBundle] = useState("everyday");
  const users = list(found?.users);
  return (
    <Card title={t("import")}>
      <p>{t("import.text")}</p>
      <Form submit={async () => setFound((await (await askFile("/files/import", { method: "POST", body: file })).json()) as Found)}>
        {(busy) => (
          <>
            <FileField label="import.file" change={setFile} accept=".db" />
            <div>
              <button type="submit" className="button" disabled={busy}>
                {t("import.read")}
              </button>
            </div>
          </>
        )}
      </Form>
      {found && (
        <>
          <h3>{t("import.found", { n: users.length })}</h3>
          <ul className="lines small">
            {users.slice(0, 200).map((u, i) => (
              <li key={`${i}-${u.name}`}>
                <bdi>{u.name}</bdi>
                <span>
                  {u.quota > 0 ? t("used.of", { used: size(u.used), all: size(u.quota) }) : t("unlimited")}
                  {" · "}
                  {new Date(u.expires).getFullYear() > 1970 ? date(u.expires) : t("noEnd")}
                </span>
              </li>
            ))}
          </ul>
          {users.some((u) => u.newPassword) && <p>{t("import.newPassword")}</p>}
          <div className="field">
            <label htmlFor={id}>{t("bundle")}</label>
            <select id={id} value={bundle} onChange={(e) => setBundle(e.target.value)}>
              {list(bundles).map((b) => (
                <option key={b.id} value={b.id}>
                  {nameOf(b)}
                </option>
              ))}
            </select>
          </div>
          <p className="help">{t("import.links")}</p>
          <div>
            <Act
              className="button main"
              disabled={users.length === 0}
              run={async () => {
                const { added } = await ask(api.POST("/import/confirm", { body: { id: found.id, bundle } }));
                setFound(undefined);
                say("import.done", { n: added });
              }}
            >
              {t("import.add")}
            </Act>
          </div>
        </>
      )}
    </Card>
  );
}
