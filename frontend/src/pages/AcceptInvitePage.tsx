import { useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ApiError, authApi } from "../api/client";
import { useAuth } from "../features/auth/AuthContext";

export function AcceptInvitePage() {
  const [searchParams] = useSearchParams();
  const token = searchParams.get("token") ?? "";
  const navigate = useNavigate();
  const { setAuthenticatedUser } = useAuth();

  const [password, setPassword] = useState("");
  const [phone, setPhone] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const inviteQuery = useQuery({
    queryKey: ["auth", "invite", token],
    queryFn: () => authApi.lookupStaffInvite(token),
    enabled: Boolean(token),
    retry: false,
  });

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setSubmitting(true);
    try {
      await authApi.acceptStaffInvite({ token, password, phone });
      const me = await authApi.me();
      await setAuthenticatedUser(me.user);
      navigate("/app");
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.message
          : "Unable to accept invitation."
      );
    } finally {
      setSubmitting(false);
    }
  };

  const inv = inviteQuery.data?.invite;

  return (
    <div className="min-h-dvh bg-slate-50 flex flex-col justify-center px-4 py-10">
      <div className="mx-auto w-full max-w-md bg-white rounded-2xl border border-slate-200 p-6 sm:p-8 shadow-xs space-y-6">
        <div className="flex items-center gap-2.5">
          <div className="h-10 w-10 rounded-xl bg-[#0f4c81] text-white flex items-center justify-center font-bold text-lg">
            +
          </div>
          <div>
            <h1 className="text-xl font-bold text-slate-900">
              Accept Staff Invitation
            </h1>
            <p className="text-xs text-slate-500">
              Join your hospital workspace on CareFlow
            </p>
          </div>
        </div>

        {!token ? (
          <div className="rounded-lg bg-red-50 border border-red-200 px-3.5 py-3 text-sm text-red-700">
            Missing invitation token.
          </div>
        ) : inviteQuery.isLoading ? (
          <p className="text-sm text-slate-500">Verifying invitation...</p>
        ) : inviteQuery.isError || !inv ? (
          <div className="space-y-3">
            <div className="rounded-lg bg-red-50 border border-red-200 px-3.5 py-3 text-sm text-red-700">
              {inviteQuery.error instanceof ApiError
                ? inviteQuery.error.message
                : "This invitation link is invalid or has expired."}
            </div>
            <Link
              to="/login"
              className="block text-center text-xs font-semibold text-[#0f4c81] hover:underline"
            >
              Go to Sign In
            </Link>
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-4">
            <div className="rounded-xl bg-sky-50 border border-sky-200 p-3.5 space-y-1 text-xs">
              <p className="font-semibold text-[#0f4c81] text-sm">
                {inv.hospital_name}
              </p>
              <p className="text-slate-700">
                Invited as:{" "}
                <strong className="capitalize">
                  {inv.role.replace("_", " ")}
                </strong>
              </p>
              <p className="text-slate-600">
                Name: <strong>{inv.full_name}</strong> ({inv.email})
              </p>
            </div>

            {error && (
              <div
                role="alert"
                className="rounded-lg bg-red-50 border border-red-200 px-3.5 py-2.5 text-sm text-red-700"
              >
                {error}
              </div>
            )}

            <div>
              <label
                htmlFor="phone"
                className="block text-xs font-semibold text-slate-700 mb-1.5"
              >
                Phone Number (optional)
              </label>
              <input
                id="phone"
                type="tel"
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
                placeholder="+234..."
                className="w-full min-h-[44px] rounded-xl border border-slate-300 px-3.5 text-sm focus:outline-none focus:ring-2 focus:ring-[#0f4c81]"
              />
            </div>

            <div>
              <label
                htmlFor="password"
                className="block text-xs font-semibold text-slate-700 mb-1.5"
              >
                Set Password (min 8 chars, if new account)
              </label>
              <input
                id="password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Create a strong password"
                className="w-full min-h-[44px] rounded-xl border border-slate-300 px-3.5 text-sm focus:outline-none focus:ring-2 focus:ring-[#0f4c81]"
              />
            </div>

            <button
              type="submit"
              disabled={submitting}
              className="w-full min-h-[46px] rounded-xl bg-[#0f766e] text-white font-semibold text-sm hover:bg-[#0d645d] disabled:opacity-60 transition"
            >
              {submitting ? "Joining..." : "Accept & Open Workspace"}
            </button>
          </form>
        )}
      </div>
    </div>
  );
}
