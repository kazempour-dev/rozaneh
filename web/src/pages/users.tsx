import { useCallback, useId, useMemo, useState } from "react";

import { api, ask, list, type User } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Ask, Card, Page, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { useBundleName, useBundles } from "./user-form";

const states = ["active", "paused", "expired", "exhausted"] as const;
const bulk = ["renew", "reset", "pause", "resume", "move", "revoke", "delete"] as const;
type Bulk = (typeof bulk)[number];
const shownAtOnce = 100;

export function UserState({ user }: { user: User }) {
  const { t } = useSpeech();
  return <strong className={user.state === "active" ? "good" : "bad"}>{t(`state.${user.state}`)}</strong>;
}

export function Devices({ user }: { user: User }) {
  const { t } = useSpeech();
  return (
    <>
      {t("devices.now", { n: user.connected, all: user.devices })}
      {user.relayed > 0 && <span className="soft small"> ({t("devices.relayed", { n: user.relayed })})</span>}
    </>
  );
}

export function Usage({ user }: { user: User }) {
  const { t, size } = useSpeech();
  if (user.quota === 0) return <span>{t("used", { used: size(user.used) })}</span>;
  return (
    <span>
      {t("used.of", { used: size(user.used), all: size(user.quota) })}{" "}
      <span className="soft small">{user.period !== "once" && `(${t(`period.${user.period}` as Key)})`}</span>
      <progress max={user.quota} value={Math.min(user.used, user.quota)} aria-hidden="true" />
    </span>
  );
}

/** When the time of a user ends, or how much begins with the first connection. */
export function Until({ user }: { user: User }) {
  const { t, date } = useSpeech();
  if (user.lasts) return t("user.waits", { n: user.lasts });
  return user.expiresAt ? date(user.expiresAt) : t("noEnd");
}

export function UsersPage() {
  const { t } = useSpeech();
  const question = useCallback(() => ask(api.GET("/users")), []);
  const { data, error, reload } = useQuery(question, 10000);
  return (
    <Page
      title={t("menu.users")}
      guide="users"
      actions={
        <>
          <a className="button" href={to("users", "plans")}>
            {t("plans")}
          </a>
          <a className="button" href={to("users", "bundles")}>
            {t("bundles")}
          </a>
          <a className="button main" href={to("users", "new")}>
            {t("user.add")}
          </a>
        </>
      }
    >
      {data ? <Table users={list(data)} reload={reload} /> : <Waiting error={error} retry={reload} />}
    </Page>
  );
}

function Table({ users, reload }: { users: User[]; reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const id = useId();
  const [search, setSearch] = useState("");
  const [state, setState] = useState("");
  const [marked, setMarked] = useState<ReadonlySet<string>>(new Set());
  const [limit, setLimit] = useState(shownAtOnce);
  const [asking, setAsking] = useState<Bulk>();
  const found = useMemo(() => {
    const words = search.trim().toLocaleLowerCase();
    return users.filter((u) => (!state || u.state === state) && u.nickname.toLocaleLowerCase().includes(words));
  }, [users, search, state]);
  const chosen = users.filter((u) => marked.has(u.id));

  if (users.length === 0) {
    return (
      <Card>
        <div className="empty">
          <h2>{t("users.empty")}</h2>
          <p className="soft">{t("users.empty.text")}</p>
          <a className="button main" href={to("users", "new")}>
            {t("user.add")}
          </a>
        </div>
      </Card>
    );
  }
  const mark = (ids: string[], on: boolean) => {
    const next = new Set(marked);
    for (const x of ids) {
      if (on) next.add(x);
      else next.delete(x);
    }
    setMarked(next);
  };
  return (
    <Card>
      <div className="row">
        <div className="field grow">
          <label htmlFor={`${id}-search`}>{t("search")}</label>
          <input id={`${id}-search`} className="input" type="search" dir="auto" value={search} onChange={(e) => setSearch(e.target.value)} />
        </div>
        <div className="field">
          <label htmlFor={`${id}-state`}>{t("filter")}</label>
          <select id={`${id}-state`} value={state} onChange={(e) => setState(e.target.value)}>
            <option value="">{t("filter.all")}</option>
            {states.map((s) => (
              <option key={s} value={s}>
                {t(`state.${s}`)}
              </option>
            ))}
          </select>
        </div>
      </div>
      {chosen.length > 0 && (
        <div className="note" role="region" aria-label={t("bulk")}>
          <strong>{t("bulk.n", { n: chosen.length })}</strong>
          <div className="row">
            {bulk.map((a) => (
              <button key={a} type="button" className={a === "delete" || a === "revoke" ? "button danger" : "button"} onClick={() => setAsking(a)}>
                {t(`action.${a}`)}
              </button>
            ))}
          </div>
        </div>
      )}
      {found.length === 0 && <p>{t("users.notFound")}</p>}
      <table className="fold" hidden={found.length === 0}>
        <thead>
          <tr>
            <th>
              <label className="check">
                <input type="checkbox" checked={found.every((u) => marked.has(u.id))} onChange={(e) => mark(found.map((u) => u.id), e.target.checked)} />
                <span className="unseen">{t("mark.all")}</span>
              </label>
            </th>
            {(["nickname", "user.state", "usage", "user.until", "devices"] as const).map((k) => (
              <th key={k}>{t(k)}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {found.slice(0, limit).map((u) => (
            <tr key={u.id}>
              <td>
                <label className="check">
                  <input type="checkbox" checked={marked.has(u.id)} onChange={(e) => mark([u.id], e.target.checked)} />
                  <span className="unseen">{t("mark", { name: u.nickname })}</span>
                </label>
              </td>
              <td>
                <a className="link" dir="auto" href={to("users", u.id)}>
                  {u.nickname}
                </a>
              </td>
              <td data-name={t("user.state")}>
                <UserState user={u} />
              </td>
              <td data-name={t("usage")}>
                <Usage user={u} />
              </td>
              <td data-name={t("user.until")}><Until user={u} /></td>
              <td data-name={t("devices")}>
                <Devices user={u} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {found.length > limit && (
        <button type="button" className="button" onClick={() => setLimit(limit + shownAtOnce)}>
          {t("more", { n: found.length - limit })}
        </button>
      )}
      {asking && (
        <AskBulk
          action={asking}
          users={chosen}
          close={() => setAsking(undefined)}
          done={async () => {
            setMarked(new Set());
            await reload();
          }}
        />
      )}
    </Card>
  );
}

function AskBulk({ action, users, close, done }: { action: Bulk; users: User[]; close: () => void; done: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const id = useId();
  const nameOf = useBundleName();
  const { data } = useBundles();
  const bundles = list(data);
  const [days, setDays] = useState("30");
  const [bundle, setBundle] = useState("everyday");
  return (
    <Ask
      title={t(`action.${action}.many`, { n: users.length })}
      yes={`action.${action}`}
      danger={action === "delete" || action === "revoke"}
      close={close}
      run={async () => {
        await ask(
          api.POST("/users/actions", {
            body: { action, ids: users.map((u) => u.id), days: action === "renew" ? Number(days) : undefined, bundle: action === "move" ? bundle : undefined },
          }),
        );
        say("done");
        await done();
      }}
    >
      <p>{t(action === "renew" ? "action.renew.how" : (`action.${action}.text` as Key))}</p>
      {action === "renew" && (
        <div className="field">
          <label htmlFor={id}>{t("span.unit")}</label>
          <input id={id} className="input" type="number" min={1} max={3650} required dir="ltr" value={days} onChange={(e) => setDays(e.target.value)} />
        </div>
      )}
      {action === "move" && (
        <div className="field">
          <label htmlFor={id}>{t("bundle")}</label>
          <select id={id} value={bundle} onChange={(e) => setBundle(e.target.value)}>
            {bundles.map((b) => (
              <option key={b.id} value={b.id}>
                {nameOf(b)}
              </option>
            ))}
          </select>
        </div>
      )}
    </Ask>
  );
}
