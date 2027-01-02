import "./styles.css";

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { App } from "./app";
import { firstLanguage, Languages } from "./i18n";
import { load } from "./i18n/load";
import { applyLook } from "./look";
import { Notices } from "./ui/notices";

applyLook();
await load(firstLanguage());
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
