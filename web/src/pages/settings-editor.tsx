import { type ReactNode, useCallback, useId, useState } from "react";

import { api, ask, list, type Schemas, type ServerSettings, type Settings } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech, type Values } from "../i18n";
import { Act, Field, Form, NumberInput, Recommended } from "../ui/form";
import { useHelp } from "../ui/help";
import { Ask, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";

export type Draft = Omit<Settings, "$schema">;
type Effect = Schemas["Effect"];

export const portHelp: Record<string, Key> = {
  "xhttp-hidden": "port.cdn.help",
  "trojan-hidden": "port.cdn.help",
  "page-hidden": "port.cdn.help",
  reality: "port.reality.help",
  control: "port.control.help",
};

const pick = (s: ServerSettings): Draft => ({
  services: s.services,
  ports: s.ports,
  realityTarget: s.realityTarget,
  weights: s.weights,
  shutdownRate: s.shutdownRate,
  hiddenOnly: s.hiddenOnly,
  directLinks: s.directLinks,
  brand: s.brand,
  website: s.website,
  names: s.names,
  configs: s.configs,
  own: s.own,
  iranByVPN: s.iranByVPN,
  torrents: s.torrents,
  filter: s.filter,
});

interface Parts {
  settings: ServerSettings;
  draft: Draft;
  change: (part: Partial<Draft>) => void;
}

/** Loads the settings, shows fields, and saves them after a preview. */
export function SettingsEditor({ children }: { children: (parts: Parts) => ReactNode }) {
  const { t } = useSpeech();
  const { say, attempt } = useNotices();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/settings")), []));
  const [changes, setChanges] = useState<Partial<Draft>>({});
  const [effects, setEffects] = useState<Effect[]>();
  if (!data) return <Waiting error={error} retry={reload} />;

  const draft = { ...pick(data), ...changes };
  const changed = JSON.stringify(draft) !== JSON.stringify(pick(data));
  const undo = async () => {
    await ask(api.POST("/settings/undo"));
    setChanges({});
    say("undone");
    await reload();
  };
  const save = async () => {
    await ask(api.PUT("/settings", { body: draft }));
    setChanges({});
    say("saved", {}, { label: t("undo"), run: () => void attempt(undo) });
    await reload();
  };
  return (
    <Form submit={async () => setEffects(list((await ask(api.POST("/settings/preview", { body: draft }))).effects))}>
      {(busy) => (
        <>
          {children({ settings: data, draft, change: (part) => setChanges({ ...changes, ...part }) })}
          <div className="row">
            <button type="submit" className="button main" disabled={busy || !changed}>
              {t("preview")}
            </button>
            {changed && (
              <button type="button" className="button quiet" onClick={() => setChanges({})}>
                {t("discard")}
              </button>
            )}
            {!changed && data.canUndo && <Act run={undo}>{t("undo.last")}</Act>}
          </div>
          {effects && (
            <Preview effects={effects} close={() => setEffects(undefined)} run={save} />
          )}
        </>
      )}
    </Form>
  );
}

const names: Record<string, string> = {
  reality: "VLESS REALITY",
  xhttp: "VLESS XHTTP",
  trojan: "Trojan",
  hysteria2: "Hysteria 2",
  amneziawg: "AmneziaWG",
  openconnect: "OpenConnect",
  shadowsocks: "Shadowsocks",
  openvpn: "OpenVPN",
};

function Preview({ effects, close, run }: { effects: Effect[]; close: () => void; run: () => Promise<void> }) {
  const { t } = useSpeech();
  return (
    <Ask title={t("preview.title")} yes="preview.apply" close={close} run={run}>
      <ul className="text">
        {effects.length === 0 && <li>{t("preview.nothing")}</li>}
        {effects.map((e) => (
          <li key={e.kind + (e.service ?? "")}>{t(`effect.${e.kind}` as Key, { name: names[e.service ?? ""] ?? t(e.service === "telegram" ? "service.telegram" : "service.dns") })}</li>
        ))}
      </ul>
      <p className="soft">{t("preview.undo")}</p>
    </Ask>
  );
}

export function PortField({ name, settings, draft, change }: Parts & { name: string }) {
  const suggested = settings.recommended.ports[name] ?? 0;
  const value = draft.ports[name] ?? 0;
  const set = (port: number) => change({ ports: { ...draft.ports, [name]: port } });
  const behindCDN = portHelp[name] === "port.cdn.help";
  return (
    <Field label={`port.${name}` as Key} help={portHelp[name] ?? "port.help"} recommended={{ is: value === suggested, reset: () => set(suggested) }}>
      {(ids) =>
        behindCDN ? (
          <select {...ids} dir="ltr" value={value} onChange={(e) => set(Number(e.target.value))}>
            {list(settings.cdnPorts).map((p) => (
              <option key={p}>{p}</option>
            ))}
          </select>
        ) : (
          <input {...ids} className="input" dir="ltr" type="number" min={1} max={65535} required value={value || ""} onChange={(e) => set(Number(e.target.value))} />
        )
      }
    </Field>
  );
}

export function TargetField({ settings, draft, change }: Parts) {
  const suggested = settings.recommended.realityTarget;
  return (
    <Field label="target" help="target.help" recommended={{ is: draft.realityTarget === suggested, reset: () => change({ realityTarget: suggested }) }}>
      {(ids) => <input {...ids} className="input" dir="ltr" required spellCheck={false} value={draft.realityTarget} onChange={(e) => change({ realityTarget: e.target.value.trim() })} />}
    </Field>
  );
}

interface NumberProps {
  label: Key;
  help: Key;
  value: number;
  suggested: number;
  step?: number;
  min: number;
  max: number;
  set: (n: number) => void;
}

export function NumberField({ label, help, value, suggested, set, ...limits }: NumberProps) {
  return (
    <Field label={label} help={help} recommended={{ is: value === suggested, reset: () => set(suggested) }}>
      {(ids) => <NumberInput {...ids} {...limits} value={value} set={set} />}
    </Field>
  );
}

export function CheckField({ label, help, values, checked, suggested, set, disabled }: { label: Key; help: Key; values?: Values; checked: boolean; suggested?: boolean; set: (on: boolean) => void; disabled?: boolean }) {
  const { t } = useSpeech();
  const id = useId();
  const { button, text } = useHelp(id, label, help, values);
  return (
    <div className="field">
      <div className="head">
        <label className="check">
          <input type="checkbox" aria-describedby={id} checked={checked} disabled={disabled} onChange={(e) => set(e.target.checked)} />
          {t(label)}
        </label>
        {button}
        {suggested !== undefined && <Recommended label={label} is={checked === suggested} reset={() => set(suggested)} />}
      </div>
      {text}
    </div>
  );
}
