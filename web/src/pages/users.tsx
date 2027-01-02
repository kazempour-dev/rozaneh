import { useCallback, useId, useMemo, useState } from "react";

import { api, ask, list, type User } from "../api/client";
import { useQuery } from "../api/query";
import { useBundles, useUsers } from "../api/shared";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Devices } from "../ui/devices";
import { Icon } from "../ui/icons";
import { Ask, Card, CopyBox, Page, QR, Sheet, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { useBundleName } from "./user-form";

export const bulk = ["renew", "reset", "pause", "resume", "move", "revoke", "delete"] as const;
export type Bulk = (typeof bulk)[number];
const shownAtOnce = 100;

export function UserState({ user }: { user: User }) {
  const { t } = useSpeech();
  return <span className={`state-of ${user.state}`}>{t(`state.${user.state}`)}</span>;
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

const day = 24 * 60 * 60 * 1000;

/** Whether an active user has at most three days or a tenth of the data left. */
export function endsSoon(u: User, now: number): boolean {
  if (u.state !== "active") return false;
  const time = u.expiresAt !== undefined && new Date(u.expiresAt).getTime() - now < 3 * day;
  return time || (u.quota > 0 && u.used >= 0.9 * u.quota);
}

const filters = ["all", "online", "soon", "ended", "paused"] as const;
type Filter = (typeof filters)[number];

const orders = ["new", "seen", "used"] as const;
type Order = (typeof orders)[number];

const lastSeen = (u: User) => (u.connected > 0 ? Infinity : u.seenAt ? new Date(u.seenAt).getTime() : 0);

const sorts: Record<Order, (a: User, b: User) => number> = {
  new: () => 0,
  // Two users who are online differ by nothing.
  seen: (a, b) => (lastSeen(a) === lastSeen(b) ? 0 : lastSeen(b) - lastSeen(a)),
  used: (a, b) => b.used - a.used,
};

const fits: Record<Filter, (u: User, now: number) => boolean> = {
  all: () => true,
  online: (u) => u.connected > 0,
  soon: endsSoon,
  ended: (u) => u.state === "expired" || u.state === "exhausted",
  paused: (u) => u.state === "paused",
};

export function UsersPage({ show }: { show?: string }) {
  const { t } = useSpeech();
  const { data, error, reload } = useUsers(10000);
  return (
    <Page
      title={t("menu.users")}
      guide="users"
      actions={
        <a className="button main" href={to("users", "new")}>
          <Icon of="add" />
          {t("user.add")}
        </a>
      }
    >
      {data ? <Table users={list(data)} reload={reload} first={filters.find((f) => f === show) ?? "all"} /> : <Waiting error={error} retry={reload} />}
    </Page>
  );
}

function Table({ users, reload, first }: { users: User[]; reload: () => Promise<void>; first: Filter }) {
  const { t, number } = useSpeech();
  const id = useId();
  const [now] = useState(() => Date.now());
  const [search, setSearch] = useState("");
  const [filter, setFilter] = useState(first);
  const [order, setOrder] = useState<Order>("new");
  const [choosing, setChoosing] = useState(false);
  const [marked, setMarked] = useState<ReadonlySet<string>>(new Set());
  const [limit, setLimit] = useState(shownAtOnce);
  const [asking, setAsking] = useState<Bulk>();
  const [linking, setLinking] = useState<User>();
  const [renewing, setRenewing] = useState<User>();
  const found = useMemo(() => {
    const words = search.trim().toLocaleLowerCase();
    return users.filter((u) => fits[filter](u, now) && (u.nickname.toLocaleLowerCase().includes(words) || u.username.includes(words))).sort(sorts[order]);
  }, [users, search, filter, order, now]);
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
          <label htmlFor={`${id}-search`} className="unseen">
            {t("search")}
          </label>
          <input id={`${id}-search`} className="input" type="search" dir="auto" placeholder={t("users.search")} value={search} onChange={(e) => setSearch(e.target.value)} />
        </div>
        <select className="order" aria-label={t("sort")} value={order} onChange={(e) => setOrder(e.target.value as Order)}>
          {orders.map((o) => (
            <option key={o} value={o}>
              {t(`sort.${o}`)}
            </option>
          ))}
        </select>
        <button
          type="button"
          className="button quiet"
          aria-pressed={choosing}
          onClick={() => {
            setChoosing(!choosing);
            setMarked(new Set());
          }}
        >
          {t(choosing ? "bulk.stop" : "bulk.start")}
        </button>
      </div>
      <div className="filters" role="group" aria-label={t("filter")}>
        {filters.map((f) => (
          <button key={f} type="button" aria-pressed={filter === f} onClick={() => setFilter(f)}>
            {t(`filter.${f}`)} <small>{number(users.filter((u) => fits[f](u, now)).length)}</small>
          </button>
        ))}
      </div>
      {choosing && (
        <div className="note" role="region" aria-label={t("bulk")}>
          <div className="row spread">
            <strong>{chosen.length > 0 ? t("bulk.n", { n: chosen.length }) : t("bulk.none")}</strong>
            <label className="check">
              <input type="checkbox" checked={found.length > 0 && found.every((u) => marked.has(u.id))} onChange={(e) => mark(found.map((u) => u.id), e.target.checked)} />
              {t("mark.all")}
            </label>
          </div>
          {chosen.length > 0 && (
            <div className="row">
              {bulk.map((a) => (
                <button key={a} type="button" className={a === "delete" || a === "revoke" ? "button danger" : "button"} onClick={() => setAsking(a)}>
                  {t(`action.${a}`)}
                </button>
              ))}
            </div>
          )}
        </div>
      )}
      {found.length === 0 && <p>{t("users.notFound")}</p>}
      <table className="fold people" hidden={found.length === 0}>
        <thead>
          <tr>
            {choosing && (
              <th>
                <span className="unseen">{t("bulk")}</span>
              </th>
            )}
            {(["nickname", "usage", "user.until", "devices"] as const).map((k) => (
              <th key={k}>{t(k)}</th>
            ))}
            <th>
              <span className="unseen">{t("actions")}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {found.slice(0, limit).map((u) => (
            <tr key={u.id}>
              {choosing && (
                <td className="pick">
                  <label className="check">
                    <input type="checkbox" checked={marked.has(u.id)} onChange={(e) => mark([u.id], e.target.checked)} />
                    <span className="unseen">{t("mark", { name: u.nickname })}</span>
                  </label>
                </td>
              )}
              <td className="who">
                <Face user={u} />
                <div>
                  <a className="link name" dir="auto" href={to("users", u.id)}>
                    {u.nickname}
                  </a>
                  <UserState user={u} />
                </div>
              </td>
              <td data-name={t("usage")}>
                <Usage user={u} />
              </td>
              <td data-name={t("user.until")}>
                <Until user={u} />
              </td>
              <td data-name={t("devices")}>
                <Devices user={u} />
              </td>
              <td className="do">
                <button type="button" className="button quiet" onClick={() => setLinking(u)}>
                  <Icon of="link" />
                  {t("user.link")}
                  <span className="unseen">: {u.nickname}</span>
                </button>
                <button type="button" className="button quiet" onClick={() => setRenewing(u)}>
                  <Icon of="renew" />
                  {t("action.renew")}
                  <span className="unseen">: {u.nickname}</span>
                </button>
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
      {linking && <LinkOf user={linking} close={() => setLinking(undefined)} />}
      {renewing && <AskBulk action="renew" users={[renewing]} close={() => setRenewing(undefined)} done={reload} />}
      {asking && (
        <AskBulk
          action={asking}
          users={chosen}
          close={() => setAsking(undefined)}
          done={async () => {
            setMarked(new Set());
            setChoosing(false);
            await reload();
          }}
        />
      )}
    </Card>
  );
}

/** The first letter of a nickname. Its ring tells whether the user is connected. */
function Face({ user }: { user: User }) {
  return (
    <span className={user.connected > 0 ? "face online" : "face"} aria-hidden="true">
      {[...user.nickname][0]}
    </span>
  );
}

/** The personal link and its QR code, without leaving the list. */
function LinkOf({ user, close }: { user: User; close: () => void }) {
  const { t } = useSpeech();
  const { data, error, reload } = useQuery(useCallback(() => ask(api.GET("/users/{id}/links", { params: { path: { id: user.id } } })), [user.id]));
  return (
    <Sheet title={t("user.link.of", { name: user.nickname })} close={close}>
      {data ? (
        <>
          <CopyBox text={data.page} label={t("links")} />
          <div className="middle">
            <QR svg={data.qr} label={t("links.qr")} />
          </div>
          <p className="soft small">{t("user.link.text")}</p>
          {user.state !== "active" && <p className="bad">{t("links.closed")}</p>}
        </>
      ) : (
        <Waiting error={error} retry={reload} />
      )}
    </Sheet>
  );
}

export function AskBulk({ action, users, close, done }: { action: Bulk; users: User[]; close: () => void; done: () => Promise<void> }) {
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
      title={users.length === 1 && users[0] ? t(`action.${action}.ask`, { name: users[0].nickname }) : t(`action.${action}.many`, { n: users.length })}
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
