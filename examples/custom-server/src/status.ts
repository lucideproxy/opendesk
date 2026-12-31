function element(selector: string) {
  const found = document.querySelector<HTMLElement>(selector);
  if (!found) throw new Error(`Missing ${selector}`);
  return found;
}

const message = element('[role="status"]');
const details = element("dl");
const button = element("button");

async function read<T>(path: string): Promise<T> {
  const response = await fetch(path);
  if (!response.ok) throw new Error(`${path} returned ${response.status}`);
  return response.json() as Promise<T>;
}

async function check() {
  button.setAttribute("disabled", "");
  message.textContent = "Checking the server…";
  try {
    const [config, app] = await Promise.all([
      read<{ name: string; routes: string[] }>("/api/config"),
      read<{ startedAt: string }>("/app/status"),
    ]);
    element("#name").textContent = config.name;
    element("#routes").textContent = config.routes.join(" → ");
    element("#started").textContent = new Date(app.startedAt).toLocaleString();
    details.hidden = false;
    message.textContent = "Both the OpenDesk API and the application responded.";
  } catch (error) {
    details.hidden = true;
    message.textContent = `Could not check the server. ${error instanceof Error ? error.message : "Try again."}`;
  } finally {
    button.removeAttribute("disabled");
  }
}

button.addEventListener("click", () => void check());
void check();
