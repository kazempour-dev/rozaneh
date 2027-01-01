import { useCallback, useState } from "react";

import { api, ask, list, type ServiceStatus } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Switch } from "../ui/form";
import { Ask, Card, Page, Waiting } from "../ui/parts";
import { useNotices } from "../ui/notices";
import { ServiceWord } from "./overview";

export function ServicesPage() {
  const { t } = useSpeech();
  const question = useCallback(() => ask(api.GET("/overview")), []);
  const { data, error, reload } = useQuery(question, 5000);
  return (
    <Page title={t("menu.services")} intro={t("services.text")} guide="users">
      {data ? (
        <Card>
          <ul className="lines">
            {list(data.services).map((s) => (
              <li key={s.id}>
                <div className="grow">
                  <a className="link" dir="auto" href={to("services", s.id)}>
                    {s.id === "dns" ? t("service.dns") : s.name}
                  </a>
                  <p className="soft small">
                    {t(`good.${s.id}` as Key)} {t("service.resistance", { level: t(`resistance.${s.resistance}` as Key) })}
                  </p>
                </div>
                <ServiceWord service={s} />
                <ServiceSwitch service={s} reload={reload} />
              </li>
            ))}
          </ul>
        </Card>
      ) : (
        <Waiting error={error} retry={reload} />
      )}
      <Card title={t("configs")}>
        <p>{t("configs.text")}</p>
        <div>
          <a className="button main" href={to("services", "configs")}>
            {t("configs.open")}
          </a>
        </div>
      </Card>
      <Card title={t("traffic")}>
        <p>{t("traffic.text")}</p>
        <div>
          <a className="button" href={to("services", "traffic")}>
            {t("traffic.open")}
          </a>
        </div>
      </Card>
      <Card title={t("services.hidden")}>
        <p>{t("services.hidden.text")}</p>
        <div>
          <a className="button" href={to("hide")}>
            {t("hide")}
          </a>
        </div>
      </Card>
    </Page>
  );
}

export function ServiceSwitch({ service: s, reload }: { service: ServiceStatus; reload: () => Promise<void> }) {
  const { t } = useSpeech();
  const { say, attempt } = useNotices();
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const name = s.id === "dns" ? t("service.dns") : s.name;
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
