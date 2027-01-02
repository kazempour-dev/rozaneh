import { useCallback, useEffect, useState } from "react";

import { api, ask, list, type NewUser, type Profile, type User, type UserInput } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { go, to } from "../route";
import { Ask, Card, CopyBox, Flow, Page, QR, useCopy, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { Devices, Until, Usage, UserState } from "./users";
import { TelegramLinks } from "./telegram-links";
import { BundlesLink, useBundleName, useBundles, UserForm } from "./user-form";

export function NewUserPage() {
  const { t } = useSpeech();
  const [made, setMade] = useState<NewUser[]>();
  const create = async (input: UserInput, count: number) => {
    if (count > 1) {
      setMade(list(await ask(api.POST("/users/batch", { body: { user: input, count } }))));
      return;
    }
    const user = await ask(api.POST("/users", { body: input }));
    go("users", user.id, "ready");
  };
  if (made) return <Made users={made} />;
  return (
    <Flow title={t("user.new")} intro={t("user.new.text")} guide="users">
      <div className="columns">
        <UserForm submit={create} button="user.create" />
        <div className="stack">
          <Card title={t("gets")}>
            <ol className="stack">
              {(["link", "qr", "kit"] as const).map((what) => (
                <li key={what}>
                  <strong>{t(`gets.${what}`)}</strong>
                  <p className="soft">{t(`gets.${what}.text`)}</p>
                </li>
              ))}
            </ol>
          </Card>
          <BundlesLink />
        </div>
      </div>
    </Flow>
  );
}

/** The links of several new users, ready to be passed on. */
function Made({ users }: { users: NewUser[] }) {
  const { t, number } = useSpeech();
  const copy = useCopy();
  useEffect(() => {
    scrollTo(0, 0);
  }, []);
  return (
    <Flow title={t("users.made", { n: number(users.length) })} intro={t("users.made.text")} guide="users">
      <div className="row">
        <button type="button" className="button main" onClick={() => void copy(users.map((u) => `${u.nickname}\n${u.page}`).join("\n\n"))}>
          {t("users.made.copy")}
        </button>
        <a className="button" href={to("users")}>
          {t("back.users")}
        </a>
      </div>
      <Card>
        <ul className="lines">
          {users.map((u) => (
            <li key={u.id}>
              <div className="stack grow">
                <a className="link" dir="auto" href={to("users", u.id)}>
                  {u.nickname}
                </a>
                <CopyBox text={u.page} label={u.nickname} />
              </div>
            </li>
          ))}
        </ul>
      </Card>
    </Flow>
  );
}

export function UserPage({ id, fresh, edit }: { id: string; fresh: boolean; edit: boolean }) {
  const { t, date } = useSpeech();
  const { say } = useNotices();
  const question = useCallback(() => ask(api.GET("/users/{id}", { params: { path: { id } } })), [id]);
  const { data: user, error, reload } = useQuery(question, 10000);
  const [editing, setEditing] = useState(edit);
  if (!user) {
    return (
      <Page title={t("user")}>
        <Waiting error={error} retry={reload} />
        <a className="link" href={to("users")}>
          {t("back.users")}
        </a>
      </Page>
    );
  }
  const editor = (
    <Card title={t("user.edit")}>
      {editing ? (
        <UserForm
          key={user.id}
          user={user}
          button="save"
          submit={async (input) => {
            await ask(api.PUT("/users/{id}", { params: { path: { id } }, body: input }));
            say("saved");
            setEditing(false);
            await reload();
          }}
        />
      ) : (
        <>
          <p className="soft">
            <Bundle user={user} />
          </p>
          <div className="row">
            <button type="button" className="button" onClick={() => setEditing(true)}>
              {t("edit")}
            </button>
            <BundlesLink />
          </div>
        </>
      )}
    </Card>
  );
  return (
    <Page
      title={user.nickname}
      intro={fresh ? t("user.ready") : undefined}
      guide="users"
      actions={
        <a className="link" href={to("users")}>
          {t("back.users")}
        </a>
      }
    >
      {fresh && <NextSteps />}
      {edit && editor}
      <div className="columns">
        <Links id={id} state={user.state} key={user.state} />
        <div className="stack">
          <Card title={t("user.state")}>
            <p>
              <UserState user={user} />
            </p>
            <Usage user={user} />
            <dl className="lines small">
              <Fact name="user.until"><Until user={user} /></Fact>
              <Fact name="devices">
                <Devices user={user} />
              </Fact>
              <Fact name="username">
                <code className="ltr">{user.username}</code>
              </Fact>
              <Fact name="user.since">{date(user.createdAt)}</Fact>
            </dl>
            {user.crowded && <p className="bad">{t("user.crowded")}</p>}
          </Card>
          <Actions user={user} done={reload} />
        </div>
      </div>
      {!edit && editor}
    </Page>
  );
}

function Fact({ name, children }: { name: Key; children: React.ReactNode }) {
  const { t } = useSpeech();
  return (
    <div>
      <dt className="soft">{t(name)}</dt>
      <dd>{children}</dd>
    </div>
  );
}

function Bundle({ user }: { user: User }) {
  const { t } = useSpeech();
  const { data } = useBundles();
  const nameOf = useBundleName();
  const services = list(user.services);
  if (services.length > 0) return t("user.byHand", { n: services.length });
  const bundle = list(data).find((b) => b.id === user.bundle);
  return bundle ? t("user.hasBundle", { name: nameOf(bundle) }) : null;
}

/** What the answers of the first run ask for. */
function NextSteps() {
  const { t } = useSpeech();
  const wanted = (sessionStorage.getItem("next") ?? "").split("+").filter(Boolean);
  if (wanted.length === 0) return null;
  return (
    <div className="note">
      <h2>{t("next")}</h2>
      <div className="row">
        {wanted.includes("edge") && (
          <a className="button main" href={to("join")}>
            {t("next.edge")}
          </a>
        )}
        {wanted.includes("domain") && (
          <>
            <a className="button" href={to("hide")}>
              {t("next.hide")}
            </a>
            <a className="button" href={to("settings")}>
              {t("next.passkey")}
            </a>
          </>
        )}
      </div>
    </div>
  );
}

function Links({ id, state }: { id: string; state: User["state"] }) {
  const { t } = useSpeech();
  const question = useCallback(() => ask(api.GET("/users/{id}/links", { params: { path: { id } } })), [id]);
  const { data, error, reload } = useQuery(question);
  if (!data) return <Waiting error={error} retry={reload} />;
  const profiles = list(data.profiles);
  const telegram = list(data.telegram);
  return (
    <>
      <Card title={t("links")}>
        <p>{t("links.text")}</p>
        <CopyBox text={data.page} label={t("links")} />
        <div className="row">
          <QR svg={data.qr} label={t("links.qr")} />
          <p className="soft grow">{t("links.qr.text")}</p>
        </div>
        {state !== "active" && <p className="bad">{t("links.closed")}</p>}
        <p className="note">{t("links.kit")}</p>
        <details>
          <summary>{t("links.each")}</summary>
          <p className="soft">{t("links.each.text")}</p>
          <p className="help">{t("links.apps")}</p>
          {profiles.length === 0 && <p>{t("links.none")}</p>}
          <ul className="lines">
            {profiles.map((p) => (
              <li key={p.name + p.kind}>
                <ProfileBox profile={p} />
              </li>
            ))}
          </ul>
        </details>
      </Card>
      {telegram.length > 0 && (
        <Card title={t("service.telegram")}>
          <p>{t("telegram.links.text")}</p>
          <TelegramLinks links={telegram} />
        </Card>
      )}
    </>
  );
}

function ProfileBox({ profile: p }: { profile: Profile }) {
  const { t } = useSpeech();
  return (
    <div className="stack grow">
      <strong dir="auto">{p.name}</strong>
      {p.address && (
        <dl className="small">
          <Fact name="address">
            <code className="ltr">{p.address}</code>
          </Fact>
          <Fact name="username">
            <code className="ltr">{p.username}</code>
          </Fact>
          <Fact name="password">
            <code className="ltr">{p.password}</code>
          </Fact>
        </dl>
      )}
      {p.text &&
        (p.fileName ? (
          <a className="link" download={p.fileName} href={`data:application/octet-stream;charset=utf-8,${encodeURIComponent(p.text)}`}>
            {t("links.file", { name: p.fileName })}
          </a>
        ) : (
          <CopyBox text={p.text} label={p.name} />
        ))}
    </div>
  );
}

function Actions({ user, done }: { user: User; done: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const [asking, setAsking] = useState<"pause" | "resume" | "renew" | "reset" | "revoke" | "delete">();
  const actions = [user.state === "paused" ? "resume" : "pause", "renew", "reset", "revoke", "delete"] as const;
  return (
    <Card title={t("actions")}>
      <div className="row">
        {actions.map((a) => (
          <button key={a} type="button" className={a === "delete" || a === "revoke" ? "button danger" : "button"} onClick={() => setAsking(a)}>
            {t(`action.${a}`)}
          </button>
        ))}
      </div>
      {asking && (
        <Ask
          title={t(`action.${asking}.ask`, { name: user.nickname })}
          yes={`action.${asking}`}
          danger={asking === "delete" || asking === "revoke"}
          close={() => setAsking(undefined)}
          run={async () => {
            await ask(api.POST("/users/actions", { body: { action: asking, ids: [user.id], days: asking === "renew" ? 30 : undefined } }));
            say("done");
            if (asking === "delete") go("users");
            else if (asking === "revoke") location.reload();
            else await done();
          }}
        >
          <p>{t(`action.${asking}.text`)}</p>
        </Ask>
      )}
    </Card>
  );
}
