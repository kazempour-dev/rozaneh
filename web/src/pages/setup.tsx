import { useEffect, useState } from "react";

import { api, ask } from "../api/client";
import { useSpeech } from "../i18n";
import { go } from "../route";
import { useSession } from "../session";
import { Choice, Form } from "../ui/form";
import { Flow } from "../ui/parts";
import { DarkWall } from "../ui/wall";

/** Three questions, then everything works. */
export function SetupPage() {
  const { t } = useSpeech();
  const change = useSession();
  const [audience, setAudience] = useState<"family" | "group">("family");
  const [domain, setDomain] = useState(false);
  const [edge, setEdge] = useState(false);
  useEffect(() => go(), []);

  const build = async () => {
    const user = await ask(api.POST("/setup", { body: { audience } }));
    // The first user's page also shows the steps that the answers ask for.
    const next = [domain && "domain", edge && "edge"].filter(Boolean).join("+");
    sessionStorage.setItem("next", next);
    go("users", user.id, "ready");
    change({ signedIn: true, needsCode: false, ready: true, passkeys: false });
  };

  return (
    <Flow title={t("setup")} intro={t("setup.intro")} back={false}>
      <div className="columns">
        <Form submit={build} className="stack wide">
          {(busy) => (
            <>
              <fieldset>
                <legend>{t("setup.audience")}</legend>
                <div className="choices">
                  <Choice name="audience" checked={audience === "family"} onChange={() => setAudience("family")} title={t("setup.family")} text={t("setup.family.text")} />
                  <Choice name="audience" checked={audience === "group"} onChange={() => setAudience("group")} title={t("setup.group")} text={t("setup.group.text")} />
                </div>
              </fieldset>
              <fieldset>
                <legend>{t("setup.domain")}</legend>
                <div className="choices">
                  <Choice name="domain" checked={!domain} onChange={() => setDomain(false)} title={t("setup.domain.no")} text={t("setup.domain.no.text")} />
                  <Choice name="domain" checked={domain} onChange={() => setDomain(true)} title={t("yes")} text={t("setup.domain.yes.text")} />
                </div>
              </fieldset>
              <fieldset>
                <legend>{t("setup.edge")}</legend>
                <div className="choices">
                  <Choice name="edge" checked={!edge} onChange={() => setEdge(false)} title={t("no")} text={t("setup.edge.no.text")} />
                  <Choice name="edge" checked={edge} onChange={() => setEdge(true)} title={t("yes")} text={t("setup.edge.yes.text")} />
                </div>
              </fieldset>
              <button type="submit" className="button main big" disabled={busy}>
                {t(busy ? "setup.building" : "setup.build")}
              </button>
              {busy && (
                <p className="soft" role="status">
                  {t("setup.building.text")}
                </p>
              )}
            </>
          )}
        </Form>
        <div className="scene hide-small">
          <DarkWall looks={["waiting", "ready", "lit"]}>
            <strong>{t("setup.wall")}</strong>
            <br />
            <span>{t("setup.wall.text")}</span>
          </DarkWall>
        </div>
      </div>
    </Flow>
  );
}
