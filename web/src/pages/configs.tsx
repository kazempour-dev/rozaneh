import { useCallback } from "react";

import { api, ask, list, type OwnConfig, type ServerSettings } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Choice, Field } from "../ui/form";
import { Card, Page } from "../ui/parts";
import { Words } from "../ui/terms";
import { CheckField, type Draft, SettingsEditor } from "./settings-editor";

const modes = ["automatic", "both", "manual"] as const;
const protocols = ["vless", "trojan", "shadowsocks"] as const;
const transports = ["raw", "xhttp", "grpc", "websocket", "httpupgrade"] as const;
const securities = ["reality", "tls"] as const;
const ciphers = ["2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "chacha20-ietf-poly1305"] as const;
const browsers = ["chrome", "firefox", "safari", "edge", "ios"] as const;
const most = 20;

const random = (from: number, size: number) => from + Math.floor(Math.random() * size);
const word = () => Array.from({ length: 8 }, () => "abcdefghijkmnpqrstuvwxyz"[random(0, 24)]).join("");

/** Keeps only the parts that belong together, and fills in what is missing. */
function fit(c: OwnConfig, site: string): OwnConfig {
  const base = { id: c.id, slot: c.slot, name: c.name, on: c.on, port: c.port, protocol: c.protocol };
  if (c.protocol === "shadowsocks") return { ...base, cipher: c.cipher ?? ciphers[0] };
  const transport = c.transport ?? "raw";
  const security = transport === "websocket" || transport === "httpupgrade" ? "tls" : (c.security ?? "reality");
  return {
    ...base,
    transport,
    security,
    fingerprint: c.fingerprint ?? "chrome",
    site: security === "reality" ? c.site || site : undefined,
    path: transport === "raw" ? undefined : c.path || `/${word()}`,
    vision: c.protocol === "vless" && transport === "raw" ? (c.vision ?? true) : undefined,
  };
}

/** The names of links, and whether Rozaneh or the owner puts the configurations together. */
export function ConfigsPage() {
  const { t } = useSpeech();
  return (
    <Page
      title={t("configs")}
      intro={t("configs.text")}
      guide="users"
      actions={
        <a className="link" href={to("services")}>
          {t("back.services")}
        </a>
      }
    >
      <SettingsEditor>
        {(parts) => (
          <>
            <Names draft={parts.draft} change={parts.change} />
            <Mode draft={parts.draft} change={parts.change} />
            {parts.draft.configs !== undefined && parts.draft.configs !== "automatic" && <Own {...parts} />}
          </>
        )}
      </SettingsEditor>
    </Page>
  );
}

interface Parts {
  draft: Draft;
  change: (part: Partial<Draft>) => void;
}

function Names({ draft, change }: Parts) {
  const { t } = useSpeech();
  const { data } = useQuery(useCallback(() => ask(api.GET("/overview")), []));
  const services = list(data?.services);
  const brand = draft.brand ?? "";
  const first = services[0];
  const example = [brand, (first && draft.names?.[first.id]) || first?.name].filter(Boolean).join(" - ");
  const rename = (id: string, name: string) => {
    const names = Object.fromEntries(Object.entries({ ...draft.names, [id]: name }).filter(([, n]) => n));
    change({ names: Object.keys(names).length > 0 ? names : undefined });
  };
  return (
    <Card title={t("names")}>
      <p className="soft">{t("names.text")}</p>
      <div className="fields">
        <Field label="names.brand" help="names.brand.help">
          {(ids) => <input {...ids} className="input" dir="auto" maxLength={40} autoComplete="off" value={brand} onChange={(e) => change({ brand: e.target.value || undefined })} />}
        </Field>
        <Field label="names.website" help="names.website.help">
          {(ids) => <input {...ids} className="input" dir="ltr" type="url" maxLength={200} placeholder="https://example.com" value={draft.website ?? ""} onChange={(e) => change({ website: e.target.value.trim() || undefined })} />}
        </Field>
      </div>
      {example && (
        <p>
          {t("names.example")} <strong dir="auto">{example}</strong>
        </p>
      )}
      <details>
        <summary>{t("names.each")}</summary>
        <p className="help">{t("names.each.help")}</p>
        <div className="fields">
          {services.map((s) => (
            <label key={s.id} className="field">
              <span className="label" dir="auto">
                {s.name}
              </span>
              <input className="input" dir="auto" maxLength={40} placeholder={s.name} value={draft.names?.[s.id] ?? ""} onChange={(e) => rename(s.id, e.target.value)} />
            </label>
          ))}
        </div>
      </details>
      <p className="note">{t("names.lock")}</p>
    </Card>
  );
}

function Mode({ draft, change }: Parts) {
  const { t } = useSpeech();
  const mode = draft.configs ?? "automatic";
  return (
    <Card title={t("configs.mode")}>
      <fieldset>
        <legend className="unseen">{t("configs.mode")}</legend>
        <div className="choices">
          {modes.map((m) => (
            <Choice
              key={m}
              name="mode"
              checked={mode === m}
              onChange={() => change({ configs: m })}
              title={
                <>
                  {t(`configs.${m}`)} {m === "automatic" && <span className="tag">{t("recommended")}</span>}
                </>
              }
              text={t(`configs.${m}.text`)}
            />
          ))}
        </div>
      </fieldset>
    </Card>
  );
}

function Own({ settings, draft, change }: Parts & { settings: ServerSettings }) {
  const { t } = useSpeech();
  const own = list(draft.own);
  const site = settings.recommended.realityTarget;
  const edit = (i: number, part: Partial<OwnConfig>) => change({ own: own.map((c, n) => (n === i ? fit({ ...c, ...part }, site) : c)) });
  const add = () =>
    change({ own: [...own, fit({ name: t("own.name.first", { n: own.length + 1 }), on: true, port: random(20000, 12000), protocol: "vless" }, site)] });
  return (
    <Card title={t("own")}>
      <p className="soft">
        <Words k="own.text" />
      </p>
      {own.map((c, i) => (
        // A new configuration has no identity until it is saved.
        <OwnEditor key={c.id ?? `new-${i}`} config={c} site={site} edit={(part) => edit(i, part)} remove={() => change({ own: own.filter((_, n) => n !== i) })} />
      ))}
      {own.length < most && (
        <div>
          <button type="button" className="button" onClick={add}>
            {t("own.add")}
          </button>
        </div>
      )}
    </Card>
  );
}

interface EditorProps {
  config: OwnConfig;
  site: string;
  edit: (part: Partial<OwnConfig>) => void;
  remove: () => void;
}

function OwnEditor({ config: c, site, edit, remove }: EditorProps) {
  const { t } = useSpeech();
  const needsTLS = c.transport === "websocket" || c.transport === "httpupgrade";
  return (
    <details className="own" open={!c.id}>
      <summary>
        <span dir="auto">{c.name || t("own.noName")}</span>
        <span className="soft small" dir="ltr">
          {[t(`protocol.${c.protocol}` as Key), c.transport && t(`transport.${c.transport}` as Key), c.port].filter(Boolean).join(" · ")}
        </span>
        {!c.on && <span className="tag">{t("off")}</span>}
      </summary>
      <div className="stack">
        <CheckField label="own.on" help="own.on.help" checked={c.on} set={(on) => edit({ on })} />
        <div className="fields">
          <Field label="own.name" help="own.name.help">
            {(ids) => <input {...ids} className="input" dir="auto" required maxLength={40} value={c.name} onChange={(e) => edit({ name: e.target.value })} />}
          </Field>
          <Pick label="own.protocol" help="own.protocol.help" value={c.protocol} values={protocols} best="vless" name={(v) => `protocol.${v}`} set={(protocol) => edit({ protocol })} />
          <Field label="own.port" help="own.port.help">
            {(ids) => <input {...ids} className="input" dir="ltr" type="number" min={1} max={65535} required value={c.port || ""} onChange={(e) => edit({ port: Number(e.target.value) })} />}
          </Field>
          {c.protocol === "shadowsocks" ? (
            <Pick label="own.cipher" help="own.cipher.help" value={c.cipher ?? ciphers[0]} values={ciphers} best={ciphers[0]} set={(cipher) => edit({ cipher })} />
          ) : (
            <>
              <Pick label="own.transport" help="own.transport.help" value={c.transport ?? "raw"} values={transports} best="raw" name={(v) => `transport.${v}`} set={(transport) => edit({ transport })} />
              <Pick
                label="own.security"
                help={needsTLS ? "own.security.only" : "own.security.help"}
                value={c.security ?? "reality"}
                values={needsTLS ? (["tls"] as const) : securities}
                best={needsTLS ? "tls" : "reality"}
                name={(v) => `security.${v}`}
                set={(security) => edit({ security })}
              />
              {c.security === "reality" && (
                <Field label="target" help="target.help" recommended={{ is: c.site === site, reset: () => edit({ site }) }}>
                  {(ids) => <input {...ids} className="input" dir="ltr" required spellCheck={false} value={c.site ?? ""} onChange={(e) => edit({ site: e.target.value.trim() })} />}
                </Field>
              )}
              {c.transport !== "raw" && (
                <Field label="own.path" help="own.path.help">
                  {(ids) => <input {...ids} className="input" dir="ltr" required spellCheck={false} maxLength={80} pattern="/[A-Za-z0-9._\/\-]*" value={c.path ?? ""} onChange={(e) => edit({ path: e.target.value.trim() })} />}
                </Field>
              )}
              <Pick label="own.fingerprint" help="own.fingerprint.help" value={c.fingerprint ?? "chrome"} values={browsers} best="chrome" name={(v) => `browser.${v}`} set={(fingerprint) => edit({ fingerprint })} />
            </>
          )}
        </div>
        {c.protocol === "vless" && c.transport === "raw" && <CheckField label="own.vision" help="own.vision.help" checked={c.vision ?? false} suggested set={(vision) => edit({ vision })} />}
        <div>
          <button type="button" className="button danger" onClick={remove}>
            {t("own.remove")}
            <span className="unseen">: {c.name}</span>
          </button>
        </div>
      </div>
    </details>
  );
}

interface PickProps<T extends string> {
  label: Key;
  help: Key;
  value: T;
  values: readonly T[];
  best: T;
  /** The name of a value. Without it, values are shown as they are. */
  name?: (value: T) => Key;
  set: (value: T) => void;
}

/** A list of values with one that is recommended. */
export function Pick<T extends string>({ label, help, value, values, best, name, set }: PickProps<T>) {
  const { t } = useSpeech();
  return (
    <Field label={label} help={help} recommended={{ is: value === best, reset: () => set(best) }}>
      {(ids) => (
        <select {...ids} value={value} onChange={(e) => set(values.find((v) => v === e.target.value) ?? best)}>
          {values.map((v) => (
            <option key={v} value={v}>
              {name ? t(name(v)) : v}
            </option>
          ))}
        </select>
      )}
    </Field>
  );
}
