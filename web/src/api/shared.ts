import { useCallback } from "react";

import { api, ask } from "./client";
import { useQuery } from "./query";

// What several pages show. Each keeps its last answer, so that going back and forth never waits.

export const useOverview = (pause = 0) => useQuery(useCallback(() => ask(api.GET("/overview")), []), { pause, name: "overview" });
export const useUsers = (pause = 0) => useQuery(useCallback(() => ask(api.GET("/users")), []), { pause, name: "users" });
export const useEdges = () => useQuery(useCallback(() => ask(api.GET("/edges")), []), { name: "edges" });
export const useBundles = () => useQuery(useCallback(() => ask(api.GET("/bundles")), []), { name: "bundles" });
export const usePlans = () => useQuery(useCallback(() => ask(api.GET("/plans")), []), { name: "plans" });
