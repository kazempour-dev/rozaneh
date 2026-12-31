import { useEffect, useId, useState } from "react";

import { api, ask, type Session } from "../api/client";
import { type Key, useSpeech } from "../i18n";
import { passkeysHere, signInWithPasskey } from "../passkey";
import { useSession } from "../session";
import { Act, Form, Secret } from "../ui/form";
import { LanguageButton, Mark } from "../ui/parts";
import { DarkWall } from "../ui/wall";

type Way = "password" | "code" | "recovery";

export function SignInPage({ session }: { session: Session }) {
  const { t } = useSpeech();
  const [way, setWay] = useState<Way>("password");
  const step = session.needsCode && way === "password" ? "code" : way;
  const title: Key = step === "password" ? "signIn" : step === "code" ? "signIn.code" : "signIn.recovery";
  useEffect(() => {
    document.title = `${t(title)} · ${t("name")}`;
  }, [t, title]);
  return (
    <div className="gate">
      <main>
        <div className="row spread">
          <span className="brand">
            <Mark />
            {t("name")}
          </span>
          <LanguageButton />
        </div>
        <div className="stack wide">
          <h1>{t(title)}</h1>
          {step === "password" && <Password passkeys={session.passkeys && passkeysHere()} />}
          {step === "code" && <Code />}
          {step === "recovery" && <Recovery />}
          {step !== "recovery" && (
            <button type="button" className="link" onClick={() => setWay("recovery")}>
              {t(step === "code" ? "signIn.noCode" : "signIn.recovery")}
            </button>
          )}
          {step === "recovery" && (
            <button type="button" className="link" onClick={() => setWay("password")}>
              {t("back")}
            </button>
          )}
        </div>
        <p className="help">
          {t("signIn.lost")} <code className="ltr">rozaneh reset-password</code> {t("signIn.lost.after")}
        </p>
      </main>
      <DarkWall looks={["lit"]}>{t("wall.motto")}</DarkWall>
    </div>
  );
}

function Password({ passkeys }: { passkeys: boolean }) {
  const { t } = useSpeech();
  const change = useSession();
  const id = useId();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  return (
    <>
      <Form submit={async () => change(await ask(api.POST("/session", { body: { username, password } })))}>
        {(busy) => (
          <>
            <div className="field">
              <label htmlFor={`${id}-name`}>{t("username")}</label>
              <input
                id={`${id}-name`}
                className="input"
                dir="ltr"
                autoComplete="username webauthn"
                autoCapitalize="none"
                spellCheck={false}
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
              />
            </div>
            <div className="field">
              <label htmlFor={`${id}-password`}>{t("password")}</label>
              <Secret id={`${id}-password`} autoComplete="current-password" required value={password} onChange={setPassword} />
            </div>
            <button type="submit" className="button main big" disabled={busy}>
              {t("signIn")}
            </button>
          </>
        )}
      </Form>
      {passkeys && (
        <>
          <div className="or">{t("or")}</div>
          <Act className="button big" run={async () => change(await signInWithPasskey())}>
            {t("signIn.passkey")}
          </Act>
        </>
      )}
    </>
  );
}

function Code() {
  const { t } = useSpeech();
  const change = useSession();
  const id = useId();
  const [code, setCode] = useState("");
  return (
    <Form submit={async () => change(await ask(api.POST("/session/code", { body: { code } })))}>
      {(busy) => (
        <>
          <div className="field">
            <label htmlFor={id}>{t("signIn.code.label")}</label>
            <input id={id} className="input" dir="ltr" inputMode="numeric" autoComplete="one-time-code" required value={code} onChange={(e) => setCode(e.target.value)} />
          </div>
          <button type="submit" className="button main big" disabled={busy}>
            {t("signIn")}
          </button>
        </>
      )}
    </Form>
  );
}

function Recovery() {
  const { t } = useSpeech();
  const change = useSession();
  const id = useId();
  const [username, setUsername] = useState("");
  const [code, setCode] = useState("");
  return (
    <Form submit={async () => change(await ask(api.POST("/session/recovery", { body: { username, code } })))}>
      {(busy) => (
        <>
          <p className="soft">{t("signIn.recovery.text")}</p>
          <div className="field">
            <label htmlFor={`${id}-name`}>{t("username")}</label>
            <input id={`${id}-name`} className="input" dir="ltr" autoComplete="username" required value={username} onChange={(e) => setUsername(e.target.value)} />
          </div>
          <div className="field">
            <label htmlFor={`${id}-code`}>{t("signIn.recovery.label")}</label>
            <input id={`${id}-code`} className="input" dir="ltr" autoComplete="off" required value={code} onChange={(e) => setCode(e.target.value)} />
          </div>
          <button type="submit" className="button main big" disabled={busy}>
            {t("signIn")}
          </button>
        </>
      )}
    </Form>
  );
}
