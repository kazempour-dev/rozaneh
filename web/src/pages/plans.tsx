import { useCallback, useId, useState } from "react";

import { api, ask, list, type Plan } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Field, Form, NumberInput } from "../ui/form";
import { Ask, Card, Page, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { CheckField } from "./settings-editor";
import { gigabyte, periods, useBundleName, useBundles } from "./user-form";

const blank: Plan = { id: "", name: "", bundle: "everyday", quota: 50 * gigabyte, period: "once", devices: 2, days: 30, later: true };
const most = 30;

export function usePlans() {
  return useQuery(useCallback(() => ask(api.GET("/plans")), []));
}

/** The name of a plan, or its limits when it has none. */
export function usePlanName() {
  const { t, size } = useSpeech();
  return (p: Plan) =>
    p.name ||
    [p.quota > 0 ? size(p.quota) : t("plan.noQuota"), p.days > 0 ? t("days", { n: p.days }) : t("noEnd"), t("plan.devices", { n: p.devices })].join(t("comma"));
}

export function PlansPage() {
  const { t } = useSpeech();
  const { say } = useNotices();
  const { data, error, reload } = usePlans();
  const nameOf = usePlanName();
  const [editing, setEditing] = useState<string>();
  const [removing, setRemoving] = useState<Plan>();
  const plans = list(data);
  const save = async (next: Plan[]) => {
    await ask(api.PUT("/plans", { body: next }));
    say("saved");
    setEditing(undefined);
    await reload();
  };
  return (
    <Page
      title={t("plans")}
      intro={t("plans.text")}
      guide="users"
      actions={
        <>
          <a className="link" href={to("users")}>
            {t("back.users")}
          </a>
          {plans.length < most && (
            <button type="button" className="button main" onClick={() => setEditing("")}>
              {t("plan.new")}
            </button>
          )}
        </>
      }
    >
      {!data && <Waiting error={error} retry={reload} />}
      {editing === "" && (
        <Card title={t("plan.new")}>
          <Editor plan={blank} save={(p) => save([...plans, p])} close={() => setEditing(undefined)} />
        </Card>
      )}
      {data && plans.length === 0 && editing !== "" && (
        <Card>
          <p>{t("plans.none")}</p>
        </Card>
      )}
      {plans.map((p) => (
        <Card key={p.id} title={nameOf(p)}>
          {editing === p.id ? (
            <Editor plan={p} save={(changed) => save(plans.map((x) => (x.id === p.id ? changed : x)))} close={() => setEditing(undefined)} />
          ) : (
            <>
              <Limits plan={p} />
              <div className="row">
                <button type="button" className="button" onClick={() => setEditing(p.id)}>
                  {t("edit")}
                  <span className="unseen">: {nameOf(p)}</span>
                </button>
                <button type="button" className="button danger" onClick={() => setRemoving(p)}>
                  {t("delete")}
                  <span className="unseen">: {nameOf(p)}</span>
                </button>
              </div>
            </>
          )}
        </Card>
      ))}
      {removing && (
        <Ask title={t("plan.delete.ask", { name: nameOf(removing) })} yes="delete" danger close={() => setRemoving(undefined)} run={() => save(plans.filter((p) => p.id !== removing.id))}>
          <p>{t("plan.delete.text")}</p>
        </Ask>
      )}
    </Page>
  );
}

function Limits({ plan: p }: { plan: Plan }) {
  const { t } = useSpeech();
  const limits = usePlanName();
  const nameOf = useBundleName();
  const { data } = useBundles();
  const bundle = list(data).find((b) => b.id === p.bundle);
  return (
    <p className="soft">
      {[
        p.name && limits({ ...p, name: "" }),
        p.quota > 0 && p.period !== "once" && t(`period.${p.period}` as Key),
        bundle && t("user.hasBundle", { name: nameOf(bundle) }),
        p.days > 0 && t(p.later ? "plan.later" : "plan.now"),
      ]
        .filter(Boolean)
        .join(t("comma"))}
    </p>
  );
}

function Editor({ plan, save, close }: { plan: Plan; save: (p: Plan) => Promise<void>; close: () => void }) {
  const { t } = useSpeech();
  const id = useId();
  const nameOf = useBundleName();
  const { data: bundles } = useBundles();
  const [draft, setDraft] = useState(plan);
  const change = (part: Partial<Plan>) => setDraft({ ...draft, ...part });
  return (
    <Form submit={() => save({ ...draft, name: draft.name.trim(), quota: Math.round(draft.quota) })}>
      {(busy) => (
        <>
          <div className="fields">
            <Field label="plan.name" help="plan.name.help">
              {(ids) => <input {...ids} className="input" dir="auto" maxLength={40} autoComplete="off" value={draft.name} onChange={(e) => change({ name: e.target.value })} />}
            </Field>
            <Field label="bundle" help="plan.bundle.help">
              {(ids) => (
                <select {...ids} value={draft.bundle} onChange={(e) => change({ bundle: e.target.value })}>
                  {list(bundles).map((b) => (
                    <option key={b.id} value={b.id}>
                      {nameOf(b)}
                    </option>
                  ))}
                </select>
              )}
            </Field>
            <Field label="quota.unit" help="plan.quota.help">
              {(ids) => <NumberInput {...ids} min={0} step="any" value={draft.quota / gigabyte} set={(n) => change({ quota: n * gigabyte })} />}
            </Field>
            <Field label="period" help="period.help">
              {(ids) => (
                <select {...ids} value={draft.period} onChange={(e) => change({ period: periods.find((p) => p === e.target.value) ?? "once" })}>
                  {periods.map((p) => (
                    <option key={p} value={p}>
                      {t(`period.${p}`)}
                    </option>
                  ))}
                </select>
              )}
            </Field>
            <Field label="span.unit" help="plan.days.help">
              {(ids) => <NumberInput {...ids} min={0} max={3650} value={draft.days} set={(days) => change({ days })} />}
            </Field>
            <Field label="devices.unit" help="devices.help">
              {(ids) => <NumberInput {...ids} min={1} max={50} value={draft.devices} set={(devices) => change({ devices })} />}
            </Field>
          </div>
          {draft.days > 0 && <CheckField label="span.later" help="span.later.help" checked={draft.later} set={(later) => change({ later })} />}
          <div className="row">
            <button type="submit" className="button main" disabled={busy} aria-describedby={id}>
              {t("save")}
            </button>
            <button type="button" className="button quiet" onClick={close}>
              {t("cancel")}
            </button>
          </div>
          <p className="help" id={id}>
            {t("plan.save.help")}
          </p>
        </>
      )}
    </Form>
  );
}
