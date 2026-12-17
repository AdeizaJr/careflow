import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { ApiError, authApi } from "../api/client";
import { AuthLayout } from "../components/AuthLayout";
import { useAuth } from "../features/auth/AuthContext";

export function LoginPage() {
  const { setAuthenticatedUser } = useAuth();
  const navigate = useNavigate();

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [needsTotp, setNeedsTotp] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const res = await authApi.login({
        email,
        password,
        totp_code: totpCode.trim() || undefined,
      });
      await setAuthenticatedUser(res.user);
      navigate("/app", { replace: true });
    } catch (err) {
      if (err instanceof ApiError && (err.code === "TOTP_REQUIRED" || err.code === "INVALID_TOTP")) {
        setNeedsTotp(true);
      }
      setError(
        err instanceof ApiError ? err.message : "Unable to sign in right now."
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AuthLayout
      title="Welcome back"
      subtitle="Sign in to your Patient Portal or Hospital Staff workspace."
    >
      {error && (
        <div
          role="alert"
          className="rounded-xl bg-red-50 border border-red-200 px-3.5 py-2.5 text-sm text-red-700"
        >
          {error}
        </div>
      )}

      <form onSubmit={handleSubmit} className="space-y-4">
        <div>
          <label
            htmlFor="email"
            className="block text-xs font-semibold text-slate-700 mb-1.5"
          >
            Email Address
          </label>
          <input
            id="email"
            type="email"
            required
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="you@example.com"
            className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300 bg-white text-slate-900 focus:outline-none focus:ring-2 focus:ring-[#0b3b66] focus:border-transparent transition"
          />
        </div>

        <div>
          <div className="flex items-center justify-between mb-1.5">
            <label
              htmlFor="password"
              className="block text-xs font-semibold text-slate-700"
            >
              Password
            </label>
            <Link
              to="/forgot-password"
              className="text-xs font-semibold text-[#0b3b66] hover:underline"
            >
              Forgot password?
            </Link>
          </div>
          <input
            id="password"
            type="password"
            required
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="••••••••"
            className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300 bg-white text-slate-900 focus:outline-none focus:ring-2 focus:ring-[#0b3b66] focus:border-transparent transition"
          />
        </div>

        {needsTotp && (
          <div>
            <label
              htmlFor="totp_code"
              className="block text-xs font-semibold text-slate-700 mb-1.5"
            >
              Authenticator Code (6 digits)
            </label>
            <input
              id="totp_code"
              type="text"
              inputMode="numeric"
              maxLength={6}
              required
              autoFocus
              value={totpCode}
              onChange={(e) => setTotpCode(e.target.value)}
              placeholder="123456"
              className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300 bg-white text-slate-900 font-mono tracking-widest focus:outline-none focus:ring-2 focus:ring-[#0b3b66] focus:border-transparent transition"
            />
          </div>
        )}

        <button
          type="submit"
          disabled={submitting}
          className="w-full min-h-[46px] rounded-xl bg-[#0b3b66] text-white font-semibold text-sm hover:bg-[#082d4f] disabled:opacity-60 transition shadow-xs"
        >
          {submitting ? "Signing in..." : "Sign in"}
        </button>
      </form>

      <p className="text-center text-sm text-slate-600 pt-1">
        New patient?{" "}
        <Link
          to="/register"
          className="font-semibold text-[#0d7a6f] hover:underline"
        >
          Create an account
        </Link>
      </p>
    </AuthLayout>
  );
}
