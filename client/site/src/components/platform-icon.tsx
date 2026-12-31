const marks = {
  windows: (
    <>
      <path fill="#70d1ff" d="M2 3h9v8H2z" />
      <path fill="#48baff" d="M12 3h9v8h-9z" />
      <path fill="#429bff" d="M2 12h9v9H2z" />
      <path fill="#3182ef" d="M12 12h9v9h-9z" />
    </>
  ),
  mac: (
    <>
      <path fill="#70b3ff" d="M4 2h16v1h1v1h1v16h-1v1h-1v1H4v-1H3v-1H2V4h1V3h1z" />
      <path fill="#dcecff" d="M13 2h7v1h1v1h1v16h-1v1h-1v1h-7v-3h-1v-6H9v-3h1V7h1V5h1V3h1z" />
      <path
        fill="#101631"
        d="M6 7h2v3H6zm10 0h2v3h-2zM5 14h1v1h2v1h8v-1h2v-1h1v2h-2v1h-2v1H9v-1H7v-1H5z"
      />
    </>
  ),
  linux: (
    <>
      <path
        fill="#464158"
        d="M10 1h4v1h2v2h1v5h1v2h1v2h1v3h1v4h-4v2H7v-2H3v-4h1v-3h1v-2h1V9h1V4h1V2h2z"
      />
      <path fill="#16151d" d="M10 2h4v1h2v6h1v2h1v2h1v3h1v3h-4v2H8v-2H4v-3h1v-3h1v-2h1V9h1V3h2z" />
      <path fill="#fff7e6" d="M8 5h3v4H8zm5 0h3v4h-3zm-4 5h6v2h1v2h1v4h-2v2H9v-2H7v-4h1v-2h1z" />
      <path fill="#17131f" d="M10 6h1v2h-1zm3 0h1v2h-1z" />
      <path
        fill="#ffbf4a"
        d="M10 8h4v1h1v1h-2v1h-2v-1H9V9h1zM4 17h3v1h1v2h1v2H3v-1H1v-2h2v-1h1zm16 0h-3v1h-1v2h-1v2h6v-1h2v-2h-2v-1h-1z"
      />
    </>
  ),
  server: (
    <>
      <path fill="#a68aff" d="M3 3h18v1h1v6h-1v1H3v-1H2V4h1zm0 10h18v1h1v6h-1v1H3v-1H2v-6h1z" />
      <path fill="#362867" d="M5 6h8v2H5zm0 10h8v2H5z" />
      <path fill="#fbf6ff" d="M17 6h2v2h-2zm0 10h2v2h-2z" />
    </>
  ),
};

export function PlatformIcon({ platform }: { platform: keyof typeof marks }) {
  return (
    <svg viewBox="0 0 24 24" width="42" height="42" aria-hidden="true" shapeRendering="crispEdges">
      {marks[platform]}
    </svg>
  );
}
