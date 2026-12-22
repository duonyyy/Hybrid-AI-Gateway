import { createContext, useContext } from "react";
import { Session } from "../lib/api/client";
export const SessionContext = createContext<Session | null>(null);
export function useSession() {
  const s = useContext(SessionContext);
  if (!s) throw new Error("Chưa kết nối");
  return s;
}
