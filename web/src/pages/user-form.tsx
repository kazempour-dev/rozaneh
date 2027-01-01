import { type ReactNode, useCallback, useId, useState } from "react";

import { api, ask, type Bundle, list, type User, type UserInput } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Choice, Form, Secret } from "../ui/form";
import { Waiting } from "../ui/parts";
import { Words } from "../ui/terms";
import { CheckField } from "./settings-editor";

export const gigabyte = 2 ** 30;
const day = 24 * 60 * 60 * 1000;
const sizes = [0, 20, 50, 100];
const spans = [0, 30, 90, 180];
const counts = [1, 2, 3, 5];
const periods = ["once", "daily", "weekly", "monthly"] as const;
type Period = (typeof periods)[number];

const nicknames = 24;

export function useBundles() {
  const question = useCallback(() => ask(api.GET("/bundles")), []);
  return useQuery(question);
}

export function useBundleName() {
  const { t } = useSpeech();
  return (b: Bundle) => (b.builtin && b.name === b.id ? t(`bundle.${b.id}` as Key) : b.name);
}

interface Props {
  user?: User;
  submit: (input: UserInput) => Promise<unknown>;
  button: Key;
}

export function UserForm({ user, submit, button }: Props) {
  const { t, number, date } = useSpeech();
  const id = useId();
  const { data: bundles, error, reload } = useBundles();
  const services = useQuery(useCallback(() => ask(api.GET("/overview")), []));
  const edges = useQuery(useCallback(() => ask(api.GET("/edges")), []));
  const nameOf = useBundleName();
  const [nickname, setNickname] = useState(user?.nickname ?? "");
  const [bundle, setBundle] = useState(user?.bundle ?? "everyday");
  const [size, setSize] = useState(String((user?.quota ?? 0) / gigabyte));
  const [period, setPeriod] = useState<Period>(periods.find((p) => p === user?.period) ?? "monthly");
  const [span, setSpan] = useState(user ? "keep" : "0");
  const [devices, setDevices] = useState(String(user?.devices ?? 3));
  const [direct, setDirect] = useState(user?.direct ?? false);
  const [username, setUsername] = useState(user?.username ?? "");
  const [password, setPassword] = useState("");
  const [byHand, setByHand] = useState((user?.services ?? []).length > 0);
  const [chosen, setChosen] = useState<string[]>(user?.services ?? []);

  if (!bundles || !services.data) return <Waiting error={error ?? services.error} retry={reload} />;

  const suggest = () => setNickname(t(`nickname.${1 + Math.floor(Math.random() * nicknames)}` as Key));
  const send = () => {
    const kept = user?.expiresAt;
    const days = Number(span);
    return submit({
      nickname,
      bundle,
      services: byHand ? chosen : [],
      quota: Math.round(Number(size) * gigabyte),
      period,
      devices: Number(devices),
      direct,
      username: username && username !== user?.username ? username : undefined,
      password: password || undefined,
      expiresAt: span === "keep" ? kept : days > 0 ? new Date(Date.now() + days * day).toISOString() : undefined,
    });
  };

  return (
    <Form submit={send} className="stack wide">
      {(busy) => (
        <>
          <div className="field">
            <label htmlFor={`${id}-name`}>{t("nickname")}</label>
            <div className="row">
              <input
                id={`${id}-name`}
                className="input grow"
                dir="auto"
                required
                maxLength={40}
                autoComplete="off"
                aria-describedby={`${id}-name-help`}
                value={nickname}
                onChange={(e) => setNickname(e.target.value)}
              />
              <button type="button" className="button quiet" onClick={suggest}>
                {t("nickname.suggest")}
              </button>
            </div>
            <p className="help" id={`${id}-name-help`}>
              {t("nickname.help")}
            </p>
          </div>

          <fieldset>
            <legend>{t("login")}</legend>
            <p className="help">{t("login.help")}</p>
            <div className="fields">
              <div className="field">
                <label htmlFor={`${id}-user`}>{t("username")}</label>
                <input
                  id={`${id}-user`}
                  className="input"
                  dir="ltr"
                  maxLength={32}
                  pattern="[a-z0-9]{1,32}"
                  autoComplete="off"
                  autoCapitalize="none"
                  spellCheck={false}
                  placeholder={user ? undefined : t("login.random")}
                  aria-describedby={`${id}-user-help`}
                  value={username}
                  onChange={(e) => setUsername(e.target.value.trim().toLowerCase())}
                />
                <p className="help" id={`${id}-user-help`}>
                  {t("login.username.help")}
                </p>
              </div>
              <div className="field">
                <label htmlFor={`${id}-password`}>{t("password")}</label>
                <Secret
                  id={`${id}-password`}
                  minLength={8}
                  maxLength={64}
                  autoComplete="new-password"
                  placeholder={t(user ? "login.keep" : "login.random")}
                  aria-describedby={`${id}-password-help`}
                  value={password}
                  onChange={setPassword}
                />
                <p className="help" id={`${id}-password-help`}>
                  {t("login.password.help")}
                </p>
              </div>
            </div>
            {user && <p className="help">{t("login.change")}</p>}
          </fieldset>

          <fieldset disabled={byHand}>
            <legend>{t("bundle")}</legend>
            <p className="help">{t("bundle.help")}</p>
            <div className="choices">
              {list(bundles).map((b) => (
                <Choice
                  key={b.id}
                  name={`${id}-bundle`}
                  checked={bundle === b.id}
                  onChange={() => setBundle(b.id)}
                  title={nameOf(b)}
                  text={b.builtin ? t(`bundle.${b.id}.text` as Key) : t("bundle.services", { n: list(b.services).length })}
                />
              ))}
            </div>
          </fieldset>

          <details open={byHand}>
            <summary>{t("services.byHand")}</summary>
            <div className="stack">
              <label className="check">
                <input type="checkbox" checked={byHand} onChange={(e) => setByHand(e.target.checked)} />
                {t("services.byHand.on")}
              </label>
              <p className="help">{t("services.byHand.help")}</p>
              {byHand && (
                <div className="choices">
                  {list(services.data?.services).map((s) => (
                    <Choice
                      key={s.id}
                      multiple
                      name={`${id}-service`}
                      checked={chosen.includes(s.id)}
                      onChange={() => setChosen(chosen.includes(s.id) ? chosen.filter((x) => x !== s.id) : [...chosen, s.id])}
                      title={s.id === "dns" ? t("service.dns") : s.name}
                      text={s.on ? undefined : t("off")}
                    />
                  ))}
                </div>
              )}
            </div>
          </details>

          <Chips
            legend="quota"
            help="quota.help"
            values={sizes}
            value={size}
            change={setSize}
            unit="quota.unit"
            name={(n) => (n === 0 ? t("unlimited") : t("unit.gb", { n: number(n) }))}
          />
          {Number(size) > 0 && (
            <div className="field">
              <label htmlFor={`${id}-period`}>{t("period")}</label>
              <select id={`${id}-period`} aria-describedby={`${id}-period-help`} value={period} onChange={(e) => setPeriod(periods.find((p) => p === e.target.value) ?? "once")}>
                {periods.map((p) => (
                  <option key={p} value={p}>
                    {t(`period.${p}`)}
                  </option>
                ))}
              </select>
              <p className="help" id={`${id}-period-help`}>
                {t("period.help")}
              </p>
            </div>
          )}
          <Chips
            legend="span"
            help="span.help"
            values={spans}
            value={span}
            change={setSpan}
            unit="span.unit"
            name={(n) => (n === 0 ? t("noEnd") : t("days", { n }))}
            keep={user && (user.expiresAt ? t("span.keep", { date: date(user.expiresAt) }) : t("span.keep.none"))}
          />
          <Chips legend="devices" help="devices.help" values={counts} value={devices} change={setDevices} unit="devices.unit" name={(n) => number(n)} />

          {list(edges.data).length > 0 && <CheckField label="direct" help="direct.help" checked={direct} suggested={false} set={setDirect} />}

          <button type="submit" className="button main big" disabled={busy || (byHand && chosen.length === 0)}>
            {t(button)}
          </button>
          {!user && <p className="help">{t("user.change.later")}</p>}
        </>
      )}
    </Form>
  );
}

interface ChipsProps {
  legend: Key;
  help: Key;
  unit: Key;
  values: number[];
  value: string;
  change: (value: string) => void;
  name: (n: number) => string;
  /** The label of the choice that changes nothing. */
  keep?: ReactNode;
}

/** A few usual values, and a box for any other. */
function Chips({ legend, help, unit, values, value, change, name, keep }: ChipsProps) {
  const { t } = useSpeech();
  const id = useId();
  const usual = value === "keep" || values.some((v) => String(v) === value);
  const [other, setOther] = useState(!usual);
  return (
    <fieldset>
      <legend>{t(legend)}</legend>
      <div className="chips">
        {keep && <Choice name={id} checked={!other && value === "keep"} onChange={() => (setOther(false), change("keep"))} title={keep} />}
        {values.map((v) => (
          <Choice key={v} name={id} checked={!other && String(v) === value} onChange={() => (setOther(false), change(String(v)))} title={name(v)} />
        ))}
        <Choice name={id} checked={other} onChange={() => setOther(true)} title={t("other")} />
      </div>
      {other && (
        <div className="field other">
          <label htmlFor={`${id}-n`}>{t(unit)}</label>
          <input id={`${id}-n`} className="input" type="number" dir="ltr" min={1} step="any" required value={value === "keep" ? "" : value} onChange={(e) => change(e.target.value)} />
        </div>
      )}
      <p className="help">
        <Words k={help} />
      </p>
    </fieldset>
  );
}

/** The link to the bundles, for pages that show the form. */
export function BundlesLink() {
  const { t } = useSpeech();
  return (
    <a className="link small" href={to("users", "bundles")}>
      {t("bundles.edit")}
    </a>
  );
}
