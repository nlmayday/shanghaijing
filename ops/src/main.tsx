import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "../../web/src/styles/tokens.css";
import "./styles/ops.css";
import { App } from "./app/App";

const root = document.getElementById("root");
if (root) {
  createRoot(root).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
}
