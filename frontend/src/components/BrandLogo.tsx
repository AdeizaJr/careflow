export function BrandLogo({
  size = "md",
  showSubtitle = false,
  subtitle = "",
}: {
  size?: "sm" | "md" | "lg";
  showSubtitle?: boolean;
  subtitle?: string;
}) {
  const iconSizes = {
    sm: "h-8 w-8 rounded-lg",
    md: "h-9 w-9 rounded-xl",
    lg: "h-11 w-11 rounded-xl",
  }[size];

  const textSizes = {
    sm: "text-sm",
    md: "text-base",
    lg: "text-xl",
  }[size];

  return (
    <div className="flex items-center gap-2.5 min-w-0">
      <div
        className={`${iconSizes} bg-gradient-to-br from-[#0b3b66] via-[#0f4c81] to-[#0d7a6f] flex items-center justify-center text-white shadow-sm shrink-0`}
      >
        <svg
          viewBox="0 0 24 24"
          fill="none"
          className="w-5 h-5"
          aria-hidden="true"
        >
          <path
            d="M12 5v14M5 12h14"
            stroke="currentColor"
            strokeWidth="2.4"
            strokeLinecap="round"
          />
          <circle cx="12" cy="12" r="9" stroke="currentColor" strokeWidth="1.5" strokeOpacity="0.3" />
        </svg>
      </div>
      <div className="min-w-0">
        <p
          className={`font-bold text-[#0b3b66] leading-tight truncate ${textSizes}`}
          style={{ fontFamily: "var(--font-display)" }}
        >
          CareFlow
        </p>
        {showSubtitle && subtitle && (
          <p className="text-[11px] font-medium text-slate-500 leading-tight truncate">
            {subtitle}
          </p>
        )}
      </div>
    </div>
  );
}
