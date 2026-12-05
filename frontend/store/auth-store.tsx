"use client";

import {
  useEffect,
  useState,
  useCallback,
  createContext,
  useContext,
} from "react";
import { useAuth as useClerkAuth, useClerk } from "@clerk/nextjs";
import { UserState } from "@/types/user";
import { getMe } from "@/lib/api/user";
import {
  getAuthToken,
  registerTokenProvider,
  setAuthToken,
} from "@/lib/api/client";

export const isClerkEnabled = Boolean(
  process.env.NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY
);

interface AuthContextType {
  user: UserState | null;
  token: string | null;
  isLoading: boolean;
  error: Error | null;
  needsOnboarding: boolean;
  loginWithToken: (newToken: string) => Promise<void>;
  logout: () => void;
  refreshUser: () => Promise<UserState | null>;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

function ClerkBackedAuthProvider({ children }: { children: React.ReactNode }) {
  const { isLoaded, isSignedIn, getToken } = useClerkAuth();
  const { signOut } = useClerk();
  const [user, setUser] = useState<UserState | null>(null);
  const [token, setTokenState] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [error, setError] = useState<Error | null>(null);

  useEffect(() => {
    registerTokenProvider(async () => {
      if (!isSignedIn) return null;
      return getToken();
    });
    return () => {
      registerTokenProvider(null);
    };
  }, [isSignedIn, getToken]);

  const fetchCurrentUser = useCallback(async (): Promise<UserState | null> => {
    if (!isLoaded) return null;
    if (!isSignedIn) {
      setUser(null);
      setTokenState(null);
      setIsLoading(false);
      return null;
    }
    try {
      const freshToken = await getToken();
      setTokenState(freshToken);
      if (!freshToken) {
        setUser(null);
        setIsLoading(false);
        return null;
      }
      const userData = await getMe();
      setUser(userData);
      setError(null);
      return userData;
    } catch (err: unknown) {
      setUser(null);
      setError(err instanceof Error ? err : new Error(String(err)));
      return null;
    } finally {
      setIsLoading(false);
    }
  }, [isLoaded, isSignedIn, getToken]);

  useEffect(() => {
    if (!isLoaded) return;
    let cancelled = false;

    async function sync() {
      if (!isSignedIn) {
        if (!cancelled) {
          setUser(null);
          setTokenState(null);
          setIsLoading(false);
        }
        return;
      }
      try {
        const freshToken = await getToken();
        if (!cancelled) setTokenState(freshToken);
        if (!freshToken) {
          if (!cancelled) {
            setUser(null);
            setIsLoading(false);
          }
          return;
        }
        const userData = await getMe();
        if (!cancelled) {
          setUser(userData);
          setError(null);
          setIsLoading(false);
        }
      } catch (err: unknown) {
        if (!cancelled) {
          setUser(null);
          setError(err instanceof Error ? err : new Error(String(err)));
          setIsLoading(false);
        }
      }
    }

    sync();
    return () => {
      cancelled = true;
    };
  }, [isLoaded, isSignedIn, getToken]);

  const loginWithToken = useCallback(
    async (newToken: string) => {
      setAuthToken(newToken);
      setTokenState(newToken);
      setIsLoading(true);
      await fetchCurrentUser();
    },
    [fetchCurrentUser]
  );

  const logout = useCallback(() => {
    setAuthToken(null);
    setTokenState(null);
    setUser(null);
    void signOut({ redirectUrl: "/login" });
  }, [signOut]);

  const needsOnboarding = Boolean(
    user && (!user.health_profile || user.locations.length === 0)
  );

  return (
    <AuthContext.Provider
      value={{
        user,
        token,
        isLoading: !isLoaded || isLoading,
        error,
        needsOnboarding,
        loginWithToken,
        logout,
        refreshUser: fetchCurrentUser,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

function TokenBackedAuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<UserState | null>(null);
  const [token, setTokenState] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [error, setError] = useState<Error | null>(null);

  const fetchCurrentUser = useCallback(async (): Promise<UserState | null> => {
    try {
      const currentToken = getAuthToken();
      if (!currentToken) {
        setUser(null);
        setIsLoading(false);
        return null;
      }
      setTokenState(currentToken);
      const userData = await getMe();
      setUser(userData);
      setError(null);
      return userData;
    } catch (err: unknown) {
      setUser(null);
      setError(err instanceof Error ? err : new Error(String(err)));
      return null;
    } finally {
      setIsLoading(false);
    }
  }, []);

  useEffect(() => {
    let cancelled = false;

    async function init() {
      try {
        const currentToken = getAuthToken();
        if (!currentToken) {
          if (!cancelled) {
            setUser(null);
            setIsLoading(false);
          }
          return;
        }
        if (!cancelled) setTokenState(currentToken);
        const userData = await getMe();
        if (!cancelled) {
          setUser(userData);
          setError(null);
          setIsLoading(false);
        }
      } catch (err: unknown) {
        if (!cancelled) {
          setUser(null);
          setError(err instanceof Error ? err : new Error(String(err)));
          setIsLoading(false);
        }
      }
    }

    init();
    return () => {
      cancelled = true;
    };
  }, []);

  const loginWithToken = useCallback(
    async (newToken: string) => {
      setAuthToken(newToken);
      setTokenState(newToken);
      setIsLoading(true);
      await fetchCurrentUser();
    },
    [fetchCurrentUser]
  );

  const logout = useCallback(() => {
    setAuthToken(null);
    setTokenState(null);
    setUser(null);
  }, []);

  const needsOnboarding = Boolean(
    user && (!user.health_profile || user.locations.length === 0)
  );

  return (
    <AuthContext.Provider
      value={{
        user,
        token,
        isLoading,
        error,
        needsOnboarding,
        loginWithToken,
        logout,
        refreshUser: fetchCurrentUser,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function AuthProvider({ children }: { children: React.ReactNode }) {
  if (isClerkEnabled) {
    return <ClerkBackedAuthProvider>{children}</ClerkBackedAuthProvider>;
  }
  return <TokenBackedAuthProvider>{children}</TokenBackedAuthProvider>;
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used within an AuthProvider");
  }
  return ctx;
}
