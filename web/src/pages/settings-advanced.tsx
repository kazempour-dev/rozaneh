import { list } from "../api/client";
import { useSpeech } from "../i18n";
import { Card, Page } from "../ui/parts";
import { Words } from "../ui/terms";
import { NumberField, PortField, SettingsEditor, TargetField } from "./settings-editor";
import { TokensCard } from "./settings-tokens";

const kilobyte = 1024;

/** What hardly anybody has to change. */
export function AdvancedPage() {
  const { t } = useSpeech();
  return (
    <Page title={t("advanced")} intro={t("advanced.text")} guide="problems">
      <SettingsEditor>
        {(parts) => {
          const { settings, draft, change } = parts;
          const weights = (part: Partial<typeof draft.weights>) => change({ weights: { ...draft.weights, ...part } });
          const best = settings.recommended.weights;
          return (
            <>
              <Card title={t("advanced.ports")}>
              <p className="help">
                <Words k="advanced.ports.text" />
              </p>
              <div className="fields">
                {list(settings.order).map((name) => (
                  <PortField key={name} name={name} {...parts} />
                ))}
              </div>
              </Card>
              <Card title={t("advanced.reality")}>
              <TargetField {...parts} />
              </Card>
              <Card title={t("advanced.scores")}>
              <p className="help">
                <Words k="health.rule.text" />
              </p>
              <div className="fields">
                <NumberField label="weight.jitter" help="weight.jitter.help" min={0} max={100} step={0.1} value={draft.weights.jitter} suggested={best.jitter} set={(jitter) => weights({ jitter })} />
                <NumberField label="weight.loss" help="weight.loss.help" min={0} max={1000} step={0.1} value={draft.weights.loss} suggested={best.loss} set={(loss) => weights({ loss })} />
                <NumberField
                  label="weight.better"
                  help="weight.better.help"
                  min={0}
                  max={90}
                  value={Math.round(draft.weights.better * 100)}
                  suggested={Math.round(best.better * 100)}
                  set={(percent) => weights({ better: percent / 100 })}
                />
                <NumberField label="weight.rounds" help="weight.rounds.help" min={1} max={100} value={draft.weights.rounds} suggested={best.rounds} set={(rounds) => weights({ rounds })} />
              </div>
              </Card>
              <Card title={t("shutdown")}>
              <NumberField
                label="rate"
                help="rate.help"
                min={1}
                max={100 * kilobyte}
                value={Math.round(draft.shutdownRate / kilobyte)}
                suggested={Math.round(settings.recommended.shutdownRate / kilobyte)}
                set={(n) => change({ shutdownRate: n * kilobyte })}
              />
              </Card>
            </>
          );
        }}
      </SettingsEditor>
      <TokensCard />
    </Page>
  );
}
