import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { ApiError, authApi } from "../api/client";
import { AuthLayout } from "../components/AuthLayout";

export function ForgotPasswordPage() {
  const [email, setEmail] = useState("");
  const [message, setMessage] = useState("");
  const [devResetLink, setDevResetLink] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setMessage("");
    setDevResetLink("");
    setSubmitting(true);
    try {
      const res = await authApi.forgotPassword(email);
      setMessage(res.message);
      if (res.dev_reset_link) {
        setDevResetLink(res.dev_reset_link);
      }
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.message
          : "Unable to request password reset."
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AuthLayout
      title="Reset your password"
      subtitle="Enter your email to receive a password reset link."
    >
      {error && (
        <div
          role="alert"
          className="rounded-xl bg-red-50 border border-red-200 px-3.5 py-2.5 text-sm text-red-700"
        >
          {error}
        </div>
      )}

      {message && (
        <div className="rounded-xl bg-emerald-50 border border-emerald-200 px-3.5 py-3 text-sm text-emerald-800 space-y-2">
          <p>{message}</p>
          {devResetLink && (
            <p className="text-xs break-all">
              Dev reset link:{" "}
              <a
                href={devResetLink}
                className="font-semibold underline text-[#0b3b66]"
              >
                {devResetLink}
              </a>
            </p>
          )}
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
            className="w-full min-h-[44px] rounded-xl border border-slate-300 px-3.5 text-sm focus:outline-none focus:ring-2 focus:ring-[#0b3b66] focus:border-transparent transition"
          />
        </div>

        <button
          type="submit"
          disabled={submitting}
          className="w-full min-h-[46px] rounded-xl bg-[#0b3b66] text-white font-semibold text-sm hover:bg-[#082d4f] disabled:opacity-60 transition shadow-xs"
        >
          {submitting ? "Sending..." : "Send Reset Link"}
        </button>
      </form>

      <p className="text-center text-xs text-slate-500">
        Remembered your password?{" "}
        <Link to="/login" className="text-[#0b3b66] font-semibold hover:underline">
          Back to Sign In
        </Link>
      </p>
    </AuthLayout>
  );
}
