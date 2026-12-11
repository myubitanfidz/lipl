interface HavenAMPLogoProps {
  size?: number;
  className?: string;
  "aria-hidden"?: boolean;
}

export function HavenAMPLogo({
  size = 24,
  className,
  "aria-hidden": ariaHidden = true,
}: HavenAMPLogoProps) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 512 512"
      width={size}
      height={size}
      fill="none"
      className={className}
      aria-hidden={ariaHidden}
    >
      <rect x="16" y="16" width="480" height="480" rx="112" fill="#0284C7" />
      <rect x="112" y="96" width="76" height="320" fill="#FFFFFF" />
      <rect x="324" y="96" width="76" height="320" fill="#FFFFFF" />
      <path
        d="M60 226 C135 288, 225 274, 290 226 C355 178, 412 204, 450 264 C404 238, 355 234, 296 270 C228 312, 130 326, 60 226 Z"
        fill="#0EA5E9"
      />
      <path
        d="M60 226 C132 280, 218 264, 286 218 C350 174, 410 198, 450 264 C402 232, 352 222, 292 256 C224 294, 132 304, 60 226 Z"
        fill="#38BDF8"
      />
      <path
        d="M60 226 C128 264, 206 244, 276 206 C344 168, 408 192, 450 264 C402 222, 350 206, 286 236 C214 270, 128 276, 60 226 Z"
        fill="#FFFFFF"
      />
    </svg>
  );
}
