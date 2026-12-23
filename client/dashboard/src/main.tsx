import { CSPProvider } from "@base-ui/react/csp-provider";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./app.tsx";
import { HOME, navigate } from "./lib/router.ts";
import "@dididesk/ui/fonts.css";
import "./index.css";

const root = document.getElementById("root");
if (!root) throw new Error("index.html has no #root element");

if (window.location.pathname === "/") navigate(HOME, { replace: true });

createRoot(root).render(
  <StrictMode>
    <CSPProvider disableStyleElements>
      <App />
    </CSPProvider>
  </StrictMode>,
);
