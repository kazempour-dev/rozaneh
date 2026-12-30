import "./styles.css";

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { App } from "./app";
import { Languages } from "./i18n";
import { applyTheme, firstTheme } from "./theme";
import { Notices } from "./ui/notices";

applyTheme(firstTheme());
const root = document.getElementById("root");
if (root) {
  createRoot(root).render(
    <StrictMode>
      <Languages>
        <Notices>
          <App />
        </Notices>
      </Languages>
    </StrictMode>,
  );
}
