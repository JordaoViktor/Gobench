import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "GoBench — API Performance Tester",
  description:
    "Minimal local-first HTTP benchmark for endpoints you own or are authorized to test.",
};

const themeScript = `
(function () {
  try {
    var stored = localStorage.getItem("gobench-theme");
    var dark = stored ? stored === "dark" : window.matchMedia("(prefers-color-scheme: dark)").matches;
    document.documentElement.classList.toggle("dark", dark);
  } catch (e) {}
})();
`;

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeScript }} />
      </head>
      <body>{children}</body>
    </html>
  );
}
