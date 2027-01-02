import { useState } from "react";

import { api, ask, list, type ServiceStatus } from "../api/client";
import { useOverview } from "../api/shared";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Switch } from "../ui/form";
import { useNotices } from "../ui/notices";
import { Ask, Page, Waiting } from "../ui/parts";
import { serviceName, serviceState } from "../ui/service";

export function ServicesPage() {
  const { t } = useSpeech();
  const { data, error, reload } = useOverview(5000);
  const services = list(data?.services);
  return (
    <Page title={t("menu.services")} intro={t("services.text")} guide="users">
      {data ? (
        ([true, false] as const).map((on) => {
          const some = services.filter((s) => s.on === on);
          return (
            some.length > 0 && (
              <section key={String(on)} className="stack">
                <h2>{t(on ? "services.on" : "services.off", { n: some.length })}</h2>
                <ul className="grid">
                  {some.map((s) => (
                    <ServiceCard key={s.id} service={s} reload={reload} />
                  ))}
                </ul>
              </section>
            )
          );
        })
      ) : (
        <Waiting error={error} retry={reload} />
      )}
    </Page>
  );
}

const levels = ["low", "medium", "high"];

function ServiceCard({ service: s, reload }: { service: ServiceStatus; reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const { key, good } = serviceState(s);
  const level = levels.indexOf(s.resistance) + 1;
  return (
    <li className="card service">
      <div className="row spread">
        <a className="link name" dir="auto" href={to("services", s.id)}>
          {serviceName(t, s)}
        </a>
        <ServiceSwitch service={s} reload={reload} />
      </div>
      <p className="soft">{t(`good.${s.id}` as Key)}</p>
      <p className="small strength">
        {level > 0 && (
          <span className="level" aria-hidden="true">
            {levels.map((x, i) => (
              <i key={x} className={i < level ? "full" : ""} />
            ))}
          </span>
        )}
        {t("service.resistance", { level: t(`resistance.${s.resistance}` as Key) })}
      </p>
      {s.on && !good && <strong className={key === "service.broken" ? "bad" : "soft"}>{t(key)}</strong>}
    </li>
  );
}

export function ServiceSwitch({ service: s, reload }: { service: ServiceStatus; reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say, attempt } = useNotices();
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const name = serviceName(t, s);
  const turn = async (on: boolean) => {
    await ask(api.PUT("/services/{id}", { params: { path: { id: s.id } }, body: { on } }));
    say(on ? "service.nowOn" : "service.nowOff", { name });
    await reload();
  };
  if (s.id === "dns" && s.needsDomain) {
    return (
      <a className="button" href={to("services", s.id)}>
        {t("service.prepare")}
      </a>
    );
  }
  return (
    <>
      <Switch
        on={s.on}
        label={name}
        disabled={busy}
        change={(on) => {
          if (!on) return setAsking(true);
          setBusy(true);
          void attempt(() => turn(true)).then(() => setBusy(false));
        }}
      />
      {asking && (
        <Ask title={t("service.off.ask", { name })} yes="turnOff" danger close={() => setAsking(false)} run={() => turn(false)}>
          <p>{t("service.off.text")}</p>
        </Ask>
      )}
    </>
  );
}
