import { useCallback, useId, useState } from "react";

import { api, ask, list, type Schemas, type Security } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { addPasskey, passkeysHere } from "../passkey";
import { Act, Form, Secret } from "../ui/form";
import { Ask, Card, CopyBox, Page, QR, useCopy, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { Words } from "../ui/terms";
import { AddressCard } from "./settings-address";

/** Where the panel is, and how its owner signs in. */
export function SecurityPage() {
  const { t } = useSpeech();
  return (
    <Page title={t("tab.security")} intro={t("security.text")} guide="setup">
      <div className="columns even">
        <SecurityCard />
        <AddressCard />
      </div>
    </Page>
  );
}

function SecurityCard() {
  const { t } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/security")), []));
  const [codes, setCodes] = useState<string[]>();
  if (!data) return <Card title={t("security")}>{<Waiting error={error} retry={reload} />}</Card>;
  return (
    <Card title={t("security")}>
      <p>{t("security.user", { name: data.username })}</p>
      {codes && <Codes codes={codes} close={() => setCodes(undefined)} />}
      <Passkeys data={data} reload={reload} />
      <Authenticator data={data} reload={reload} show={setCodes} />
      <h3>{t("recovery")}</h3>
      <p className="help">{t("recovery.help")}</p>
      <p>{t("recovery.left", { n: data.recoveryCodes })}</p>
      <div>
        <Act
          run={async () => {
            setCodes(list((await ask(api.POST("/security/recovery"))).codes));
            await reload();
          }}
        >
          {t("recovery.new")}
        </Act>
      </div>
      <Username now={data.username} reload={reload} />
      <Password />
    </Card>
  );
}

function Codes({ codes, close }: { codes: string[]; close: () => void }) {
  const { t } = useSpeech();
  const copy = useCopy();
  return (
    <div className="note" role="status">
      <strong>{t("recovery.save")}</strong>
      <ul className="codes" dir="ltr">
        {codes.map((c) => (
          <li key={c}>
            <code>{c}</code>
          </li>
        ))}
      </ul>
      <div className="row">
        <button type="button" className="button" onClick={() => void copy(codes.join("\n"))}>
          {t("copy")}
        </button>
        <button type="button" className="button" onClick={close}>
          {t("recovery.saved")}
        </button>
      </div>
    </div>
  );
}

function Passkeys({ data, reload }: { data: Security; reload: () => Promise<void> }) {
  const { t, date } = useSpeech();
  const { say } = useNotices();
  const keys = list(data.passkeys);
  const [renaming, setRenaming] = useState<string>();
  const [removing, setRemoving] = useState<Schemas["PasskeyInfo"]>();
  const possible = data.passkeysPossible && passkeysHere();
  return (
    <>
      <h3>
        <Words k="passkeys" />
      </h3>
      <p className="help">
        <Words k={possible ? "passkeys.help" : "passkeys.impossible"} />
      </p>
      <ul className="lines">
        {keys.map((k) => (
          <li key={k.id}>
            {renaming === k.id ? (
              <NameForm
                label="passkey.name"
                button="save"
                first={k.name}
                submit={async (name) => {
                  await ask(api.PUT("/security/passkeys/{id}", { params: { path: { id: k.id } }, body: { name } }));
                  setRenaming(undefined);
                  await reload();
                }}
              />
            ) : (
              <>
                <span>
                  <strong>
                    <bdi>{k.name}</bdi>
                  </strong>{" "}
                  <span className="soft small">{date(k.createdAt)}</span>
                  {!k.usable && <span className="bad small"> {t("passkey.old")}</span>}
                </span>
                <span className="row">
                  <button type="button" className="link" onClick={() => setRenaming(k.id)}>
                    {t("rename")}
                    <span className="unseen">: {k.name}</span>
                  </button>
                  <button type="button" className="link bad" onClick={() => setRemoving(k)}>
                    {t("delete")}
                    <span className="unseen">: {k.name}</span>
                  </button>
                </span>
              </>
            )}
          </li>
        ))}
      </ul>
      {possible && (
        <NameForm
          label="passkey.name"
          button="passkey.add"
          submit={async (name) => {
            await addPasskey(name);
            say("passkey.added");
            await reload();
          }}
        />
      )}
      {removing && (
        <Ask
          title={t("passkey.remove.ask", { name: removing.name })}
          yes="delete"
          danger
          close={() => setRemoving(undefined)}
          run={async () => {
            await ask(api.DELETE("/security/passkeys/{id}", { params: { path: { id: removing.id } } }));
            await reload();
          }}
        >
          <p>{t(keys.length === 1 ? "passkey.remove.last" : "passkey.remove.text")}</p>
        </Ask>
      )}
    </>
  );
}

function Authenticator({ data, reload, show }: { data: Security; reload: () => Promise<void>; show: (codes: string[]) => void }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const id = useId();
  const [fresh, setFresh] = useState<Schemas["Authenticator"]>();
  const [code, setCode] = useState("");
  const [removing, setRemoving] = useState(false);
  return (
    <>
      <h3>
        <Words k="totp" />
      </h3>
      <p className="help">{t("totp.help")}</p>
      {data.totp ? (
        <div className="row">
          <strong className="good">{t("on")}</strong>
          <button type="button" className="button danger" onClick={() => setRemoving(true)}>
            {t("turnOff")}
          </button>
        </div>
      ) : fresh ? (
        <>
          <p>{t("totp.scan")}</p>
          <QR svg={fresh.qr} label={t("totp.qr")} />
          <CopyBox text={fresh.key} label={t("totp.key")} />
          <Form
            submit={async () => {
              const { codes } = await ask(api.POST("/security/totp/confirm", { body: { code } }));
              setFresh(undefined);
              setCode("");
              say("totp.on");
              show(list(codes));
              await reload();
            }}
          >
            {(busy) => (
              <>
                <div className="field">
                  <label htmlFor={id}>{t("totp.code")}</label>
                  <input id={id} className="input" dir="ltr" inputMode="numeric" autoComplete="one-time-code" required value={code} onChange={(e) => setCode(e.target.value)} />
                </div>
                <div className="row">
                  <button type="submit" className="button main" disabled={busy}>
                    {t("turnOn")}
                  </button>
                  <button type="button" className="button quiet" onClick={() => setFresh(undefined)}>
                    {t("cancel")}
                  </button>
                </div>
              </>
            )}
          </Form>
        </>
      ) : (
        <div>
          <Act run={async () => setFresh(await ask(api.POST("/security/totp")))}>{t("totp.start")}</Act>
        </div>
      )}
      {removing && (
        <Ask
          title={t("totp.off.ask")}
          yes="turnOff"
          danger
          close={() => setRemoving(false)}
          run={async () => {
            await ask(api.DELETE("/security/totp"));
            await reload();
          }}
        >
          <p>{t("totp.off.text")}</p>
        </Ask>
      )}
    </>
  );
}

function Username({ now, reload }: { now: string; reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const id = useId();
  const [username, setUsername] = useState(now);
  const [password, setPassword] = useState("");
  return (
    <details>
      <summary>{t("adminName.change")}</summary>
      <Form
        submit={async () => {
          await ask(api.POST("/security/username", { body: { username, password } }));
          setPassword("");
          say("adminName.changed");
          await reload();
        }}
      >
        {(busy) => (
          <>
            <div className="field">
              <label htmlFor={`${id}-name`}>{t("adminName.new")}</label>
              <input id={`${id}-name`} className="input" dir="ltr" required minLength={3} maxLength={40} autoComplete="username" autoCapitalize="none" spellCheck={false} aria-describedby={`${id}-help`} value={username} onChange={(e) => setUsername(e.target.value)} />
              <p className="help" id={`${id}-help`}>
                {t("adminName.help")}
              </p>
            </div>
            <div className="field">
              <label htmlFor={`${id}-now`}>{t("password.old")}</label>
              <Secret id={`${id}-now`} autoComplete="current-password" required value={password} onChange={setPassword} />
            </div>
            <div>
              <button type="submit" className="button" disabled={busy || username === now}>
                {t("adminName.change")}
              </button>
            </div>
          </>
        )}
      </Form>
    </details>
  );
}

function Password() {
  const { t } = useSpeech();
  const { say } = useNotices();
  const id = useId();
  const [old, setOld] = useState("");
  const [fresh, setFresh] = useState("");
  return (
    <details>
      <summary>{t("password.change")}</summary>
      <Form
        submit={async () => {
          await ask(api.POST("/security/password", { body: { old, new: fresh } }));
          setOld("");
          setFresh("");
          say("password.changed");
        }}
      >
        {(busy) => (
          <>
            <div className="field">
              <label htmlFor={`${id}-old`}>{t("password.old")}</label>
              <Secret id={`${id}-old`} autoComplete="current-password" required value={old} onChange={setOld} />
            </div>
            <div className="field">
              <label htmlFor={`${id}-new`}>{t("password.new")}</label>
              <Secret id={`${id}-new`} autoComplete="new-password" required aria-describedby={`${id}-help`} value={fresh} onChange={setFresh} />
              <p className="help" id={`${id}-help`}>
                {t("password.help")}
              </p>
            </div>
            <div>
              <button type="submit" className="button" disabled={busy}>
                {t("password.change")}
              </button>
            </div>
          </>
        )}
      </Form>
    </details>
  );
}

function NameForm({ label, button, submit, first = "" }: { label: Key; button: Key; submit: (name: string) => Promise<unknown>; first?: string }) {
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
