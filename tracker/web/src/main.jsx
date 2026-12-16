import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { HashRouter } from "react-router-dom";
import "./styles.css";
import { applyBrand } from "./brand.js";
import App from "./App.jsx";

applyBrand();
// A hash router: the page is a file on disk, so addresses live after the "#".
createRoot(document.getElementById("root")).render(
  <StrictMode><HashRouter><App /></HashRouter></StrictMode>,
);
