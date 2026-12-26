import { createRoot } from "react-dom/client";
import { App } from "./app/App";
import "./style.css";
import "./features/overview/topology.css";
import "./app/responsive.css";

createRoot(document.getElementById("root")!).render(<App />);
