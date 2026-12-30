import { useCallback, useId, useState } from "react";

import { api, ask, list } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { Form } from "../ui/form";
import { Ask, Card, CopyBox } from "../ui/parts";
import { Words } from "../ui/terms";

const scopes = ["read", "users", "admin"] as const;
type Scope = (typeof scopes)[number];

export function TokensCard() {
  const { t, date } = useSpeech();
  const id = useId();
  const { data, reload } = useQuery(useCallback(() => ask(api.GET("/tokens")), []));
  const [name, setName] = useState("");
  const [scope, setScope] = useState<Scope>("read");
  const [secret, setSecret] = useState<string>();
  const [removing, setRemoving] = useState<{ id: string; name: string }>();
  return (
    <Card title={t("tokens")}>
      <p className="soft">
        <Words k="tokens.text" />
      </p>
      {secret && (
        <div className="note" role="status">
          <strong>{t("tokens.once")}</strong>
          <CopyBox text={secret} label={t("tokens")} />
        </div>
      )}
      <ul className="lines">
        {list(data).map((x) => (
          <li key={x.id}>
            <span>
              <bdi>{x.name}</bdi>{" "}
              <span className="soft small">
                {t(`scope.${x.scope}` as Key)} · {date(x.createdAt)}
              </span>
            </span>
            <button type="button" className="link bad" onClick={() => setRemoving(x)}>
              {t("delete")}
              <span className="unseen">: {x.name}</span>
            </button>
          </li>
        ))}
      </ul>
      <Form
        submit={async () => {
          setSecret((await ask(api.POST("/tokens", { body: { name, scope } }))).secret);
          setName("");
          await reload();
        }}
      >
        {(busy) => (
          <>
            <div className="field">
              <label htmlFor={`${id}-name`}>{t("tokens.name")}</label>
              <input id={`${id}-name`} className="input" dir="auto" required maxLength={40} value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <div className="field">
              <label htmlFor={`${id}-scope`}>{t("scope")}</label>
              <select id={`${id}-scope`} value={scope} onChange={(e) => setScope(scopes.find((s) => s === e.target.value) ?? "read")}>
                {scopes.map((s) => (
                  <option key={s} value={s}>
                    {t(`scope.${s}`)}
                  </option>
                ))}
              </select>
              <p className="help">{t("scope.help")}</p>
            </div>
            <div>
              <button type="submit" className="button" disabled={busy}>
                {t("tokens.add")}
              </button>
            </div>
          </>
        )}
      </Form>
      {removing && (
        <Ask
          title={t("tokens.remove.ask", { name: removing.name })}
          yes="delete"
          danger
          close={() => setRemoving(undefined)}
          run={async () => {
            await ask(api.DELETE("/tokens/{id}", { params: { path: { id: removing.id } } }));
            await reload();
          }}
        >
          <p>{t("tokens.remove.text")}</p>
        </Ask>
      )}
    </Card>
  );
}
