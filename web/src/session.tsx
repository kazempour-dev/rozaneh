import { createContext, useContext } from "react";

import type { Session } from "./api/client";

export const SessionContext = createContext<(session: Session) => void>(() => {});

/** Tells the app that the sign-in changed. */
export const useSession = () => useContext(SessionContext);
