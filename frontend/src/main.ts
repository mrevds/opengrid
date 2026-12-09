import "./styles/main.css";
import { getBackend } from "./bridge/api";
import { AppShell } from "./ui/AppShell";

async function bootstrap(): Promise<void> {
  const root = document.getElementById("app");
  if (!root) return;

  try {
    const api = getBackend();
    const shell = new AppShell(root, api);
    await shell.mount();
  } catch (err) {
    root.textContent = `OpenGrid failed to initialize: ${String(err)}`;
  }
}

void bootstrap();
