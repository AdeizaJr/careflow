import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, authApi, type Actor } from "../../api/client";

export type WorkspaceMode = "patient" | "staff";

interface AuthContextValue {
  user: Actor | null;
  isLoading: boolean;
  workspace: WorkspaceMode;
  activeHospitalId: string | null;
  setWorkspace: (mode: WorkspaceMode) => void;
  setActiveHospitalId: (hospitalId: string) => void;
  setAuthenticatedUser: (user: Actor) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  // Keep explicit React state override so login/logout transitions are synchronous
  // and never race with TanStack Query cache updates or in-flight /auth/me calls.
  const [userOverride, setUserOverride] = useState<Actor | null | undefined>(
    undefined
  );
  const [preferredMode, setPreferredMode] = useState<WorkspaceMode | null>(null);
  const [selectedHospitalId, setSelectedHospitalId] = useState<string | null>(
    null
  );

  const meQuery = useQuery({
    queryKey: ["auth", "me"],
    queryFn: async () => {
      try {
        const res = await authApi.me();
        return res.user;
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          return null;
        }
        throw err;
      }
    },
    retry: false,
    staleTime: 60_000,
  });

  const user = userOverride !== undefined ? userOverride : (meQuery.data ?? null);
  const isLoading = userOverride === undefined && meQuery.isLoading;

  const uniqueHospitals = useMemo(() => {
    if (!user) return [];
    const seen = new Set<string>();
    return user.memberships.filter((m) => {
      if (seen.has(m.hospital_id)) return false;
      seen.add(m.hospital_id);
      return true;
    });
  }, [user]);

  const workspace: WorkspaceMode = useMemo(() => {
    if (!user) return "patient";
    if (preferredMode === "staff" && uniqueHospitals.length > 0) return "staff";
    if (preferredMode === "patient" && user.patient_id) return "patient";
    if (uniqueHospitals.length > 0 && !user.patient_id) return "staff";
    return "patient";
  }, [user, preferredMode, uniqueHospitals.length]);

  const activeHospitalId = useMemo(() => {
    if (uniqueHospitals.length === 0) return null;
    if (
      selectedHospitalId &&
      uniqueHospitals.some((h) => h.hospital_id === selectedHospitalId)
    ) {
      return selectedHospitalId;
    }
    return uniqueHospitals[0].hospital_id;
  }, [uniqueHospitals, selectedHospitalId]);

  const setAuthenticatedUser = useCallback(
    async (actor: Actor) => {
      await queryClient.cancelQueries();
      // Remove all non-auth queries so a previous user's cached PHI never flashes,
      // while keeping the active ["auth", "me"] observer intact.
      queryClient.removeQueries({
        predicate: (q) => q.queryKey[0] !== "auth",
      });
      queryClient.setQueryData(["auth", "me"], actor);
      setUserOverride(actor);
      setPreferredMode(null);
      setSelectedHospitalId(null);
    },
    [queryClient]
  );

  const logout = useCallback(async () => {
    await queryClient.cancelQueries();
    try {
      await authApi.logout();
    } catch {
      // Clear local session state even if network call fails
    }
    queryClient.removeQueries({
      predicate: (q) => q.queryKey[0] !== "auth",
    });
    queryClient.setQueryData(["auth", "me"], null);
    setUserOverride(null);
    setPreferredMode(null);
    setSelectedHospitalId(null);
  }, [queryClient]);

  return (
    <AuthContext.Provider
      value={{
        user,
        isLoading,
        workspace,
        activeHospitalId,
        setWorkspace: setPreferredMode,
        setActiveHospitalId: setSelectedHospitalId,
        setAuthenticatedUser,
        logout,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside AuthProvider");
  return ctx;
}
