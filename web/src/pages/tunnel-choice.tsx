import { useState } from "react";

import { api, ask, type Edge, list, type TunnelChoice } from "../api/client";
import { type Key, useSpeech } from "../i18n";
import { Choice, Field, Form } from "../ui/form";
import { useNotices } from "../ui/notices";
import { Words } from "../ui/terms";
import { Pick } from "./configs";
import { CheckField } from "./settings-editor";

const carriers = ["stealth", "http", "websocket"] as const;
const byExit = new Set(["rathole", "backpack"]);
const reversible = new Set(["gost", "gost-ws"]);

/** Whether Rozaneh or the owner chooses the tunnels of a server in Iran. */
export function TunnelsOf({ edge, reload }: { edge: Edge; reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const [manual, setManual] = useState(edge.manual);
  const [tunnels, setTunnels] = useState<TunnelChoice[]>(list(edge.tunnels));
  const [changed, setChanged] = useState(false);
  const edit = (next: TunnelChoice[]) => {
    setTunnels(next);
    setChanged(true);
  };
  const turn = (on: boolean) => {
    setManual(on);
    setChanged(on !== edge.manual);
  };
  const move = (i: number, by: number) => {
    const next = [...tunnels];
    const [one] = next.splice(i, 1);
    if (one) next.splice(i + by, 0, one);
    edit(next);
  };
  const last = tunnels.filter((c) => c.kind !== "dns").length - 1;
  return (
    <details>
      <summary>
        {t("tunnelMode")}: {t(edge.manual ? "tunnelMode.manual" : "tunnelMode.automatic")}
      </summary>
      {!edge.selects ? (
        <p className="note">{t("tunnelMode.old")}</p>
      ) : (
        <Form
          submit={async () => {
            await ask(api.PUT("/edges/{id}/tunnels", { params: { path: { id: edge.id } }, body: { tunnels: manual ? tunnels : [] } }));
            setChanged(false);
            say("saved");
            await reload();
          }}
        >
          {(busy) => (
            <>
              <fieldset>
                <legend className="unseen">{t("tunnelMode")}</legend>
                <div className="choices">
                  <Choice
                    name={`mode-${edge.id}`}
                    checked={!manual}
                    onChange={() => turn(false)}
                    title={
                      <>
                        {t("tunnelMode.automatic")} <span className="tag">{t("recommended")}</span>
                      </>
                    }
                    text={t("tunnelMode.automatic.text")}
                  />
                  <Choice name={`mode-${edge.id}`} checked={manual} onChange={() => turn(true)} title={t("tunnelMode.manual")} text={t("tunnelMode.manual.text")} />
                </div>
              </fieldset>
              {manual && (
                <ol className="stack">
                  {tunnels.map((c, i) => (
                    <li key={c.kind} className="own">
                      <One
                        choice={c}
                        up={c.kind !== "dns" && i > 0 ? () => move(i, -1) : undefined}
                        down={c.kind !== "dns" && i < last ? () => move(i, 1) : undefined}
                        edit={(part) => edit(tunnels.map((x, n) => (n === i ? { ...x, ...part } : x)))}
                      />
                    </li>
                  ))}
                </ol>
              )}
              <div>
                <button type="submit" className="button main" disabled={busy || !changed}>
                  {t("save")}
                </button>
              </div>
              <p className="help">{t("tunnelMode.save")}</p>
            </>
          )}
        </Form>
      )}
    </details>
  );
}

interface OneProps {
  choice: TunnelChoice;
  up?: () => void;
  down?: () => void;
  edit: (part: Partial<TunnelChoice>) => void;
}

function One({ choice: c, up, down, edit }: OneProps) {
  const { t } = useSpeech();
  const name = t(`path.${c.kind}` as Key);
  return (
    <div className="stack">
      <div className="row spread">
        <label className="check">
          <input type="checkbox" checked={c.on} onChange={(e) => edit({ on: e.target.checked })} />
          <bdi>{name}</bdi>
        </label>
        {(up ?? down) && (
          <div className="row">
            <button type="button" className="button quiet" disabled={!up} onClick={up}>
              {t("tunnel.up")}
              <span className="unseen">: {name}</span>
            </button>
            <button type="button" className="button quiet" disabled={!down} onClick={down}>
              {t("tunnel.down")}
              <span className="unseen">: {name}</span>
            </button>
          </div>
        )}
      </div>
      <p className="help">
        <Words k={`path.${c.kind}.text` as Key} /> {byExit.has(c.kind) && t("tunnel.byExit")}
      </p>
      {c.on && c.kind !== "dns" && (
        <div className="fields">
          <Field label="tunnel.port" help={c.kind === "hysteria2" ? "tunnel.port.udp" : "tunnel.port.help"}>
            {(ids) => <input {...ids} className="input" dir="ltr" type="number" min={1} max={65535} required value={c.port || ""} onChange={(e) => edit({ port: Number(e.target.value) })} />}
          </Field>
          {c.kind === "backpack" && <Pick label="tunnel.carrier" help="tunnel.carrier.help" value={c.carrier ?? "stealth"} values={carriers} best="stealth" name={(v) => `carrier.${v}`} set={(carrier) => edit({ carrier })} />}
          {reversible.has(c.kind) && <CheckField label="edge.reverse" help="edge.reverse.help" checked={c.reverse} set={(reverse) => edit({ reverse })} />}
        </div>
      )}
    </div>
  );
}
