import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { ApiError, authApi } from "../api/client";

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
    <div className="min-h-dvh bg-slate-50 flex flex-col justify-center px-4 py-10">
      <div className="mx-auto w-full max-w-md bg-white rounded-2xl border border-slate-200 p-6 sm:p-8 shadow-xs space-y-6">
        <div className="flex items-center gap-2.5">
          <div className="h-10 w-10 rounded-xl bg-[#0f4c81] text-white flex items-center justify-center font-bold text-lg">
            +
          </div>
          <div>
            <h1 className="text-xl font-bold text-slate-900">
              Reset your password
            </h1>
            <p className="text-xs text-slate-500">
              Enter your email to receive a password reset link
            </p>
          </div>
        </div>

        {error && (
          <div
            role="alert"
            className="rounded-lg bg-red-50 border border-red-200 px-3.5 py-2.5 text-sm text-red-700"
          >
            {error}
          </div>
        )}

        {message && (
          <div className="rounded-lg bg-emerald-50 border border-emerald-200 px-3.5 py-3 text-sm text-emerald-800 space-y-2">
            <p>{message}</p>
            {devResetLink && (
              <p className="text-xs break-all">
                Dev reset link:{" "}
                <a
                  href={devResetLink}
                  className="font-semibold underline text-[#0f4c81]"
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
              className="w-full min-h-[44px] rounded-xl border border-slate-300 px-3.5 text-sm focus:outline-none focus:ring-2 focus:ring-[#0f4c81]"
            />
          </div>

          <button
            type="submit"
            disabled={submitting}
            className="w-full min-h-[46px] rounded-xl bg-[#0f4c81] text-white font-semibold text-sm hover:bg-[#0c3d68] disabled:opacity-60 transition"
          >
            {submitting ? "Sending..." : "Send Reset Link"}
          </button>
        </form>

        <p className="text-center text-xs text-slate-500">
          Remembered your password?{" "}
          <Link to="/login" className="text-[#0f4c81] font-semibold hover:underline">
            Back to Sign In
          </Link>
        </p>
      </div>
    </div>
  );
}
