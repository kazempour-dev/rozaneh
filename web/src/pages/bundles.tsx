import { useCallback, useId, useState } from "react";

import { api, ask, type Bundle, list } from "../api/client";
import { useQuery } from "../api/query";
import { useSpeech } from "../i18n";
import { to } from "../route";
import { Choice, Form } from "../ui/form";
import { Ask, Card, Page, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { useBundleName, useBundles } from "./user-form";

const blank: Bundle = { id: "", name: "", builtin: false, all: false, services: [] };

export function BundlesPage() {
  const { t } = useSpeech();
  const { data, error, reload } = useBundles();
  const nameOf = useBundleName();
  const [editing, setEditing] = useState<string>();
  const [removing, setRemoving] = useState<Bundle>();
  const finish = async () => {
    setEditing(undefined);
    await reload();
  };
  return (
    <Page
      title={t("bundles")}
      intro={t("bundles.text")}
      guide="users"
      actions={
        <>
          <a className="link" href={to("users")}>
            {t("back.users")}
          </a>
          <button type="button" className="button main" onClick={() => setEditing("")}>
            {t("bundle.new")}
          </button>
        </>
      }
    >
      {!data && <Waiting error={error} retry={reload} />}
      {editing === "" && (
        <Card title={t("bundle.new")}>
          <Editor bundle={blank} done={finish} />
        </Card>
      )}
      {list(data).map((b) => (
        <Card key={b.id} title={nameOf(b)}>
          {editing === b.id ? (
            <Editor bundle={{ ...b, name: nameOf(b) }} done={finish} />
          ) : (
            <>
              <p className="soft">{b.all ? t("bundle.everything.text") : <ServiceNames ids={list(b.services)} />}</p>
              <div className="row">
                <button type="button" className="button" onClick={() => setEditing(b.id)}>
                  {t("edit")}
                  <span className="unseen">: {nameOf(b)}</span>
                </button>
                {!b.builtin && (
                  <button type="button" className="button danger" onClick={() => setRemoving(b)}>
                    {t("delete")}
                    <span className="unseen">: {nameOf(b)}</span>
                  </button>
                )}
              </div>
            </>
          )}
        </Card>
      ))}
      {removing && (
        <Ask
          title={t("bundle.delete.ask", { name: removing.name })}
          yes="delete"
          danger
          close={() => setRemoving(undefined)}
          run={async () => {
            await ask(api.DELETE("/bundles/{id}", { params: { path: { id: removing.id } } }));
            await reload();
          }}
        >
          <p>{t("bundle.delete.text")}</p>
        </Ask>
      )}
    </Page>
  );
}

function useServices() {
  return useQuery(useCallback(() => ask(api.GET("/overview")), []));
}

function ServiceNames({ ids }: { ids: string[] }) {
  const { t } = useSpeech();
  const { data } = useServices();
  return list(data?.services)
    .filter((s) => ids.includes(s.id))
    .map((s) => (s.id === "dns" ? t("service.dns") : s.name))
    .join(t("comma"));
}

function Editor({ bundle, done }: { bundle: Bundle; done: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say } = useNotices();
  const id = useId();
  const { data } = useServices();
  const [name, setName] = useState(bundle.name);
  const [all, setAll] = useState(bundle.all);
  const [chosen, setChosen] = useState<string[]>(list(bundle.services));
  const save = async () => {
    // A built-in name stays translated until the owner writes another one.
    const same = bundle.builtin && name === bundle.name;
    await ask(api.PUT("/bundles", { body: { ...bundle, name: same ? bundle.id : name, all, services: all ? [] : chosen } }));
    say("bundle.saved");
    await done();
  };
  return (
    <Form submit={save}>
      {(busy) => (
        <>
          <div className="field">
            <label htmlFor={id}>{t("bundle.name")}</label>
            <input id={id} className="input" dir="auto" required maxLength={40} value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <label className="check">
            <input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} />
            {t("bundle.all")}
          </label>
          {!all && (
            <div className="choices">
              {list(data?.services).map((s) => (
                <Choice
                  key={s.id}
                  multiple
                  name={`${id}-service`}
                  checked={chosen.includes(s.id)}
                  onChange={() => setChosen(chosen.includes(s.id) ? chosen.filter((x) => x !== s.id) : [...chosen, s.id])}
                  title={s.id === "dns" ? t("service.dns") : s.name}
                />
              ))}
            </div>
          )}
          <p className="help">{t("bundle.save.help")}</p>
          <div className="row">
            <button type="submit" className="button main" disabled={busy || (!all && chosen.length === 0)}>
              {t("save")}
            </button>
            <button type="button" className="button quiet" onClick={() => void done()}>
              {t("cancel")}
            </button>
          </div>
        </>
      )}
    </Form>
  );
}
