import { useCallback, useId, useMemo, useState } from "react";

import { api, ask, type Edge, list, type PathHistory } from "../api/client";
import { useQuery } from "../api/query";
import { type Key, useSpeech } from "../i18n";
import { to } from "../route";
import { Card, Page, Waiting } from "../ui/parts";
import { Words } from "../ui/terms";
import { serviceState } from "./overview";
import { Causes } from "./tunnels";
import { serviceName } from "../ui/service";

const spans = [24, 72, 168] as const;

export function HealthPage() {
  const { t } = useSpeech();
  const id = useId();
  const [hours, setHours] = useState<number>(24);
  const overview = useQuery(useCallback(() => ask(api.GET("/overview")), []), 10000);
  const history = useQuery(useCallback(() => ask(api.GET("/history", { params: { query: { hours } } })), [hours]), 60000);
  const edges = list(overview.data?.edges);
  return (
    <Page title={t("menu.health")} intro={t("health.text")} guide="problems">
      {!overview.data && <Waiting error={overview.error} retry={overview.reload} />}
      {overview.data && edges.length === 0 && (
        <Card title={t("health.noEdge")}>
          <p>{t("wall.noView")}</p>
          <p className="soft">{t("health.noEdge.text")}</p>
          <div>
            <a className="button" href={to("join")}>
              {t("join")}
            </a>
          </div>
        </Card>
      )}
      {edges.length > 0 && (
        <div className="field span">
          <label htmlFor={id}>{t("health.span")}</label>
          <select id={id} value={hours} onChange={(e) => setHours(Number(e.target.value))}>
            {spans.map((h) => (
              <option key={h} value={h}>
                {t(`health.${h}`)}
              </option>
            ))}
          </select>
        </div>
      )}
      {edges.map((e) => (
        <EdgeHistory key={e.id} edge={e} paths={list(history.data).filter((p) => p.edgeId === e.id)} hours={hours} />
      ))}
      {overview.data && (
        <Card title={t("health.services")}>
          <p className="soft">{t("health.services.text")}</p>
          <ul className="lines">
            {list(overview.data.services)
              .filter((s) => s.on)
              .map((s) => {
                const { key, good } = serviceState(s);
                return (
                  <li key={s.id}>
                    <span dir="auto">{serviceName(t, s)}</span>
                    <strong className={good ? "good" : key === "service.broken" ? "bad" : "soft"}>{t(good ? "health.runs" : key)}</strong>
                  </li>
                );
              })}
          </ul>
        </Card>
      )}
      <Card title={t("health.rule")}>
        <p>
          <Words k="health.rule.text" />
        </p>
      </Card>
    </Page>
  );
}

const slots = 48;

function EdgeHistory({ edge, paths, hours }: { edge: Edge; paths: PathHistory[]; hours: number }) {
  const { t } = useSpeech();
  return (
    <Card title={t("wall.paths", { name: edge.name })}>
      <Causes paths={list(edge.paths)} />
      {paths.length === 0 && <p>{t("health.none")}</p>}
      <ul className="lines">
        {paths.map((p) => (
          <li key={p.path}>
            <Bars history={p} hours={hours} />
          </li>
        ))}
      </ul>
      <p className="legend small">
        {(["good", "lit", "weak", "closed", "none"] as const).map((k) => (
          <span key={k}>
            <i className={k} aria-hidden="true" /> {t(`legend.${k}`)}
          </span>
        ))}
      </p>
    </Card>
  );
}

function Bars({ history, hours }: { history: PathHistory; hours: number }) {
  const { t, number } = useSpeech();
  const [now] = useState(() => Date.now());
  const points = list(history.points);
  const bars = useMemo(() => {
    const step = (hours * 60 * 60 * 1000) / slots;
    const last = Math.floor(now / step);
    const looks = Array<string>(slots).fill("none");
    for (const p of list(history.points)) {
      const i = slots - 1 - (last - Math.floor(new Date(p.at).getTime() / step));
      if (i >= 0 && i < slots) looks[i] = p.alive < 50 ? "closed" : p.alive < 95 || p.loss >= 10 ? "weak" : p.active ? "lit" : "good";
    }
    return looks;
  }, [history.points, hours, now]);
  const alive = Math.round(points.reduce((sum, p) => sum + p.alive, 0) / (points.length || 1));
  const good = points.filter((p) => p.alive > 0);
  const delay = Math.round(good.reduce((sum, p) => sum + p.rtt, 0) / (good.length || 1));
  return (
    <div className="stack tight grow">
      <div className="row spread">
        <strong dir="auto">{t(`path.${history.path}` as Key)}</strong>
        <span className="small">{t("health.sum", { alive: number(alive), delay: number(delay) })}</span>
      </div>
      <div className="history" aria-hidden="true">
        {bars.map((look, i) => (
          <i key={i} className={look} />
        ))}
      </div>
    </div>
  );
}
