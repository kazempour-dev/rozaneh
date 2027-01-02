import { useSpeech } from "../i18n";

type Speak = ReturnType<typeof useSpeech>["t"];

/** Most services have a name of their own. The others get one in the language of the panel. */
export function serviceName(t: Speak, service: { id: string; name: string }): string {
  if (service.id === "dns") return t("service.dns");
  if (service.id === "telegram") return t("service.telegram");
  return service.name;
}
