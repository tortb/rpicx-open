"use client";

import {
  createContext,
  useContext,
  useState,
  useEffect,
  useCallback,
  type ReactNode,
} from "react";
import { restoreSession, clearSession, type AuthUser } from "@/lib/auth";
import { apiFetch } from "@/lib/auth";

type AuthState = {
  isAuthenticated: boolean;
  isLoading: boolean;
  user: AuthUser | null;
  logout: () => Promise<void>;
};

const AuthContext = createContext<AuthState>({
  isAuthenticated: false,
  isLoading: true,
  user: null,
  logout: async () => {},
});

export function AuthProvider({ children }: { children: ReactNode }) {
  const [isAuthenticated, setIsAuthenticated] = useState(false);
  const [isLoading, setIsLoading] = useState(true);
  const [user, setUser] = useState<AuthUser | null>(null);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const ok = await restoreSession();
        if (!alive) return;
        setIsAuthenticated(ok);
        if (ok) {
          // 尝试获取用户信息
          try {
            const userData = await apiFetch<AuthUser>("/me");
            if (alive) setUser(userData);
          } catch {
            // 获取用户信息失败不影响认证状态
          }
        }
      } finally {
        if (alive) setIsLoading(false);
      }
    })();
    return () => {
      alive = false;
    };
  }, []);

  const logout = useCallback(async () => {
    const { logout: doLogout } = await import("@/lib/auth");
    setIsAuthenticated(false);
    setUser(null);
    clearSession();
    await doLogout();
  }, []);

  return (
    <AuthContext.Provider value={{ isAuthenticated, isLoading, user, logout }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  return useContext(AuthContext);
}
