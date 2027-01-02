import { useCallback, useEffect, useId, useState } from "react";

import { api, ask, askFile, type Edge, list, type Schemas } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Act, Choice, Form } from "../ui/form";
import { Card, CopyBox, Page, Waiting } from "../ui/parts";
import { Steps, type StepState } from "../ui/progress";
import { Words } from "../ui/terms";
import { Wall, Window } from "../ui/wall";

type Invitation = Schemas["Invitation"];

export function JoinPage() {
  const { t } = useSpeech();
  const [invitation, setInvitation] = useState<Invitation>();
  const [accepted, setAccepted] = useState<string>();
  return (
    <Page back={["tunnels"]} title={t("join")} intro={t("join.text")} guide="iran-server">
      {accepted ? (
        <Accepted id={accepted} />
      ) : (
        <div className="columns">
          <div className="stack wide">
            <Card title={t("join.one")}>
              {invitation ? (
                <Command key={invitation.id} invitation={invitation} />
              ) : (
                <>
                  <p>{t("join.one.text")}</p>
                  <Act className="button main" run={async () => setInvitation(await ask(api.POST("/edges/invitations")))}>
                    {t("join.make")}
                  </Act>
                </>
              )}
            </Card>
            {invitation && <Progress key={invitation.id} invitation={invitation} again={async () => setInvitation(await ask(api.POST("/edges/invitations")))} />}
          </div>
          <Offline accepted={setAccepted} />
        </div>
      )}
    </Page>
  );
}

function Command({ invitation }: { invitation: Invitation }) {
  const { t } = useSpeech();
  const minutes = useMinutes(invitation.expiresAt);
  return (
    <>
      <p>{t("join.command")}</p>
      <CopyBox text={invitation.command} label={t("join.one")} />
      <p className="help">{minutes > 0 ? t("join.minutes", { n: minutes }) : t("join.expired")}</p>
      <details>
        <summary>{t("join.how")}</summary>
        <ol className="text">
          <li>
            <Words k="join.how.ssh" />
          </li>
          <li>{t("join.how.paste")}</li>
          <li>{t("join.how.back")}</li>
        </ol>
      </details>
    </>
  );
}

function useMinutes(end: string): number {
  const left = useCallback(() => Math.max(0, Math.ceil((new Date(end).getTime() - Date.now()) / 60000)), [end]);
  const [minutes, setMinutes] = useState(left);
  useEffect(() => {
    const timer = setInterval(() => setMinutes(left()), 5000);
    return () => clearInterval(timer);
  }, [left]);
  return minutes;
}

const measured = (e?: Edge) => list(e?.paths).some((p) => p.state !== "unknown" && p.state !== "waiting");
const lit = (e?: Edge) => list(e?.paths).some((p) => p.state === "lit");

function Progress({ invitation, again }: { invitation: Invitation; again: () => Promise<void> }) {
  const { t } = useSpeech();
  const { data } = useQuery(useCallback(() => ask(api.GET("/edges/invitations/{id}", { params: { path: { id: invitation.id } } })), [invitation.id]), { pause: 2500 });
  const edge = data?.edge;
  const passed = [!!data?.used, !!edge?.online, measured(edge), lit(edge)];
  const names: Key[] = ["join.step.code", "join.step.connect", "join.step.test", "join.step.lit"];
  const next = passed.indexOf(false);
  const state = (i: number): StepState => (passed[i] ? "done" : i === next && (i > 0 || !data?.expired) ? "running" : data?.expired ? "failed" : "waiting");
  return (
    <Card title={t("join.two")}>
      <Steps steps={names.map((name, i) => ({ name, state: state(i) }))} />
      {data?.expired && (
        <div className="note bad">
          <p>{t("join.expired")}</p>
          <Act run={again}>{t("join.make.again")}</Act>
        </div>
      )}
      {edge && lit(edge) && <Finished edge={edge} />}
    </Card>
  );
}

function Accepted({ id }: { id: string }) {
  const { t } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/edges")), []), { pause: 2500 });
  const edge = list(data).find((e) => e.id === id);
  if (!edge) return <Waiting error={error} retry={reload} />;
  const passed = [edge.online, measured(edge), lit(edge)];
  const next = passed.indexOf(false);
  const names: Key[] = ["join.step.connect", "join.step.test", "join.step.lit"];
  return (
    <Card title={t("join.two")}>
      <Steps steps={names.map((name, i) => ({ name, state: passed[i] ? "done" : i === next ? "running" : "waiting" }))} />
      {!edge.online && <p className="help">{t("join.reply.wait", { address: edge.address })}</p>}
      {lit(edge) && <Finished edge={edge} />}
    </Card>
  );
}

function Finished({ edge }: { edge: Edge }) {
  const { t, number } = useSpeech();
  return (
    <>
      <Wall title={t("join.done")}>
        {list(edge.paths).map((p) => (
          <Window key={p.id} name={t(`path.${p.id}` as Key)} look={p.state} state={t(`path.state.${p.state}`)} detail={p.state === "lit" ? t("path.delay", { ms: number(p.rtt) }) : undefined} />
        ))}
      </Wall>
      <p>{t("join.done.text")}</p>
      <a className="button main" href={to("tunnels")}>
        {t("join.see")}
      </a>
    </>
  );
}

function Offline({ accepted }: { accepted: (id: string) => void }) {
  const { t } = useSpeech();
  const id = useId();
  const [arch, setArch] = useState("amd64");
  const [code, setCode] = useState("");
  const [saved, setSaved] = useState(false);
  const download = async () => {
    const response = await askFile(`/files/edge/${arch}`);
    const link = document.createElement("a");
    link.href = URL.createObjectURL(await response.blob());
    link.download = `rozaneh-edge-${arch}.tar.gz`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 60000);
    setSaved(true);
  };
  return (
    <Card title={t("offline")} tone="warm">
      <p>{t("offline.text")}</p>
      <fieldset>
        <legend>
          <Words k="offline.arch" />
        </legend>
        <div className="chips">
          <Choice name={id} checked={arch === "amd64"} onChange={() => setArch("amd64")} title={t("arch.amd64")} />
          <Choice name={id} checked={arch === "arm64"} onChange={() => setArch("arm64")} title={t("arch.arm64")} />
        </div>
      </fieldset>
      <Act run={download}>{t("offline.download")}</Act>
      {saved && (
        <>
          <p>{t("offline.run")}</p>
          <CopyBox text={`tar xzf rozaneh-edge-${arch}.tar.gz && sudo bash rozaneh-edge/run.sh`} label={t("offline")} />
        </>
      )}
      <Form submit={async () => accepted((await ask(api.POST("/edges/replies", { body: { code: code.trim() } }))).id)}>
        {(busy) => (
          <>
            <div className="field">
              <label htmlFor={`${id}-code`}>{t("reply")}</label>
              <textarea id={`${id}-code`} dir="ltr" rows={3} required spellCheck={false} aria-describedby={`${id}-help`} value={code} onChange={(e) => setCode(e.target.value)} />
              <p className="help" id={`${id}-help`}>
                <Words k="reply.help" />
              </p>
            </div>
            <button type="submit" className="button night" disabled={busy}>
              {t("reply.send")}
            </button>
          </>
        )}
      </Form>
    </Card>
  );
}
