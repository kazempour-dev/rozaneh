import { type ReactNode, useId, useState } from "react";

import { type Bundle, list, type Plan, type User, type UserInput } from "../api/client";
import { useBundles, useEdges, useOverview, usePlans } from "../api/shared";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Choice, Field, Form, NumberInput, Secret } from "../ui/form";
import { Group } from "../ui/help";
import { Waiting } from "../ui/parts";
import { usePlanName } from "./plans";
import { CheckField } from "./settings-editor";
import { serviceName } from "../ui/service";

export const gigabyte = 2 ** 30;
const day = 24 * 60 * 60 * 1000;
const sizes = [0, 20, 50, 100];
const spans = [0, 30, 90, 180];
const counts = [1, 2, 3, 5];
export const periods = ["once", "daily", "weekly", "monthly"] as const;
type Period = (typeof periods)[number];

const nicknames = 24;

export function useBundleName() {
  const { t } = useSpeech();
  return (b: Bundle) => (b.builtin && b.name === b.id ? t(`bundle.${b.id}` as Key) : b.name);
}

interface Props {
  user?: User;
  /** Shows the rarely needed part at once. */
  open?: boolean;
  /** The count is 1 for a user who exists already. */
  submit: (input: UserInput, count: number) => Promise<unknown>;
  button: Key;
}

export function UserForm({ user, open = false, submit, button }: Props) {
  const { t, number, date } = useSpeech();
  const id = useId();
  const { data: bundles, error, reload } = useBundles();
  const services = useOverview();
  const edges = useEdges();
  const nameOf = useBundleName();
  const [nickname, setNickname] = useState(user?.nickname ?? "");
  const [bundle, setBundle] = useState(user?.bundle ?? "everyday");
  const [size, setSize] = useState(String((user?.quota ?? 0) / gigabyte));
  const [period, setPeriod] = useState<Period>(periods.find((p) => p === user?.period) ?? "monthly");
  const [span, setSpan] = useState(user ? "keep" : "0");
  const [later, setLater] = useState(false);
  const [more, setMore] = useState(open || (user?.services ?? []).length > 0);
  const [count, setCount] = useState(1);
  const [devices, setDevices] = useState(String(user?.devices ?? 3));
  const [direct, setDirect] = useState(user?.direct ?? false);
  const [username, setUsername] = useState(user?.username ?? "");
  const [password, setPassword] = useState("");
  const [byHand, setByHand] = useState((user?.services ?? []).length > 0);
  const [chosen, setChosen] = useState<string[]>(user?.services ?? []);

  if (!bundles || !services.data) return <Waiting error={error ?? services.error} retry={reload} />;

  const several = count > 1;
  const suggest = () => setNickname(t(`nickname.${1 + Math.floor(Math.random() * nicknames)}` as Key));
  const send = () => {
    const kept = user?.expiresAt;
    const days = Number(span);
    const input = {
      nickname,
      bundle,
      services: byHand ? chosen : [],
      quota: Math.round(Number(size) * gigabyte),
      period,
      devices: Number(devices),
      direct,
      username: !several && username && username !== user?.username ? username : undefined,
      password: (!several && password) || undefined,
    };
    if (span === "keep") return submit({ ...input, expiresAt: kept, lasts: user?.lasts }, count);
    if (days > 0 && later) return submit({ ...input, lasts: Math.ceil(days) }, count);
    return submit({ ...input, expiresAt: days > 0 ? new Date(Date.now() + days * day).toISOString() : undefined }, count);
  };
  const follow = (p: Plan) => {
    setBundle(p.bundle);
    setByHand(false);
    setSize(String(p.quota / gigabyte));
    setPeriod(periods.find((x) => x === p.period) ?? "once");
    setSpan(String(p.days));
    setLater(p.days > 0 && p.later);
    setDevices(String(p.devices));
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

          {!user && <FromPlan follow={follow} />}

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
            <Field label="period" help="period.help">
              {(ids) => (
                <select {...ids} value={period} onChange={(e) => setPeriod(periods.find((p) => p === e.target.value) ?? "once")}>
                  {periods.map((p) => (
                    <option key={p} value={p}>
                      {t(`period.${p}`)}
                    </option>
                  ))}
                </select>
              )}
            </Field>
          )}
          <Chips
            legend="span"
            help="span.help"
            values={spans}
            value={span}
            change={setSpan}
            unit="span.unit"
            name={(n) => (n === 0 ? t("noEnd") : t("days", { n }))}
            keep={user && (user.lasts ? t("user.waits", { n: user.lasts }) : user.expiresAt ? t("span.keep", { date: date(user.expiresAt) }) : t("span.keep.none"))}
          />
          {Number(span) > 0 && <CheckField label="span.later" help="span.later.help" checked={later} set={setLater} />}
          <Chips legend="devices" help="devices.help" values={counts} value={devices} change={setDevices} unit="devices.unit" name={(n) => number(n)} />

          <details className="own" open={more} onToggle={(e) => setMore(e.currentTarget.open)}>
            <summary>
              <span>{t("user.more")}</span>
              <small className="soft">{t(user ? "user.more.edit" : "user.more.text")}</small>
            </summary>
            <div className="stack wide">
              <Group id={`${id}-bundle`} label="bundle" help="bundle.help" disabled={byHand}>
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
              </Group>
              <CheckField label="services.byHand.on" help="services.byHand.help" checked={byHand} set={setByHand} />
              {byHand && (
                <div className="choices">
                  {list(services.data?.services).map((s) => (
                    <Choice
                      key={s.id}
                      multiple
                      name={`${id}-service`}
                      checked={chosen.includes(s.id)}
                      onChange={() => setChosen(chosen.includes(s.id) ? chosen.filter((x) => x !== s.id) : [...chosen, s.id])}
                      title={serviceName(t, s)}
                      text={s.on ? undefined : t("off")}
                    />
                  ))}
                </div>
              )}

              <Group id={`${id}-login`} label="login" help="login.help" hidden={several}>
                <div className="fields">
                  <Field label="username" help="login.username.help">
                    {(ids) => (
                      <input
                        {...ids}
                        className="input"
                        dir="ltr"
                        maxLength={32}
                        pattern="[a-z0-9]{1,32}"
                        autoComplete="off"
                        autoCapitalize="none"
                        spellCheck={false}
                        placeholder={user ? undefined : t("login.random")}
                        value={username}
                        onChange={(e) => setUsername(e.target.value.trim().toLowerCase())}
                      />
                    )}
                  </Field>
                  <Field label="password" help="login.password.help">
                    {(ids) => <Secret {...ids} minLength={8} maxLength={64} autoComplete="new-password" placeholder={t(user ? "login.keep" : "login.random")} value={password} onChange={setPassword} />}
                  </Field>
                </div>
                {user && <p className="help">{t("login.change")}</p>}
              </Group>

              {!user && (
                <Field label="count" help="count.help">
                  {(ids) => <NumberInput {...ids} min={1} max={100} value={count} set={setCount} />}
                </Field>
              )}
              {list(edges.data).length > 0 && <CheckField label="direct" help="direct.help" checked={direct} suggested={false} set={setDirect} />}
            </div>
          </details>

          <button type="submit" className="button main big" disabled={busy || (byHand && chosen.length === 0)}>
            {several ? t("users.create", { n: number(count) }) : t(button)}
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
  const [wanted, setOther] = useState(false);
  // A plan can bring a value that has no button.
  const other = wanted || !usual;
  return (
    <Group id={id} label={legend} help={help}>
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
    </Group>
  );
}

function FromPlan({ follow }: { follow: (p: Plan) => void }) {
  const { t } = useSpeech();
  const { data } = usePlans();
  const nameOf = usePlanName();
  const id = useId();
  const [chosen, setChosen] = useState<string>();
  const plans = list(data);
  if (plans.length === 0) return null;
  return (
    <Group id={id} label="plan.from" help="plan.from.help">
      <div className="chips">
        {plans.map((p) => (
          <Choice key={p.id} name={id} checked={chosen === p.id} onChange={() => (setChosen(p.id), follow(p))} title={nameOf(p)} />
        ))}
      </div>
      <a className="link small" href={to("users", "plans")}>
        {t("plans.edit")}
      </a>
    </Group>
  );
}
