// Frontend von „Schul-Apps“: zeigt die Apps der Zentrale als Kacheln mit
// Symbol und Namen. Ein Klick öffnet die App in einem neuen Tab, es wird
// nichts eingebettet. Die Liste holt der Server von der Zentrale; Symbole
// und Namen kommen von dort (meist Emojis, als Text dargestellt).
import { h } from "/js/client.js";

/** Ersatzsymbol, wenn die Zentrale keins liefert: der Anfangsbuchstabe. */
function symbolOf(app) {
  return app.symbol || (app.name[0] || "?").toUpperCase();
}

const LOOPBACK = /^(localhost|127\.\d+\.\d+\.\d+|\[::1\]|0\.0\.0\.0)$/i;

/**
 * Läuft die Zentrale auf demselben Rechner wie die DigiLernbühne und meldet
 * Adressen mit localhost, zeigen sie auf jedem Schülergerät auf das Gerät
 * selbst. Dann gilt der Rechnername, unter dem diese Seite geladen wurde.
 */
export function reachableUrl(raw, here = location.hostname) {
  try {
    const u = new URL(raw);
    if (LOOPBACK.test(u.hostname) && here && !LOOPBACK.test(here)) {
      u.hostname = here;
      return u.toString();
    }
  } catch { /* unverändert lassen */ }
  return raw;
}

function tile(app) {
  const inner = [
    h("span", { class: "schulapps-symbol", "aria-hidden": "true" }, symbolOf(app)),
    h("span", { class: "schulapps-name" }, app.name),
    app.ready ? null : h("span", { class: "schulapps-wartet" }, "startet …"),
  ];
  return h("a", {
    class: `schulapps-kachel${app.ready ? "" : " wartet"}`,
    href: reachableUrl(app.url), target: "_blank", rel: "noopener noreferrer",
    title: app.description ? `${app.name}: ${app.description}` : app.name,
  }, ...inner);
}

/**
 * Wählt Spalten und Zeilen so, dass die Kacheln möglichst groß werden und
 * die Werkzeugkachel füllen (wenig ungenutzter Rand).
 */
export function bestGrid(n, w, h, gap) {
  let best = { cols: 1, rows: 1, size: 0 };
  for (let cols = 1; cols <= Math.max(1, n); cols++) {
    const rows = Math.ceil(n / cols);
    const cw = (w - (cols - 1) * gap) / cols;
    const ch = (h - (rows - 1) * gap) / rows;
    // Kacheln dürfen etwas breiter als hoch sein, aber nicht beliebig.
    const size = Math.min(cw, ch * 1.25);
    if (size > best.size) best = { cols, rows, size: Math.max(0, Math.min(cw, ch)) };
  }
  return best;
}

function tilesView(el, role) {
  const grid = h("div", { class: "schulapps-raster" });
  const empty = h("p", { class: "schulapps-leer" });
  el.append(grid, empty);
  let count = 0;
  // Auf der Tafel und in der Schüler-Bühne hat die Kachel eine feste Größe,
  // die die App-Kacheln ausfüllen. In der Schülerspalte gilt ein festes Raster.
  const fits = () => role === "tafel" || !!el.closest(".student-stage");

  function layout() {
    if (!fits() || !count) {
      grid.classList.remove("passend");
      grid.style.removeProperty("--spalten");
      grid.style.removeProperty("--zeilen");
      grid.style.removeProperty("--kachel");
      return;
    }
    const w = el.clientWidth;
    const hgt = el.clientHeight;
    if (!w || !hgt) return;
    const gap = Math.max(4, Math.min(w, hgt) * 0.03);
    const g = bestGrid(count, w, hgt, gap);
    grid.classList.add("passend");
    grid.style.setProperty("--spalten", String(g.cols));
    grid.style.setProperty("--zeilen", String(g.rows));
    grid.style.setProperty("--kachel", `${Math.floor(g.size)}px`);
    grid.style.setProperty("--abstand", `${Math.floor(gap)}px`);
  }
  new ResizeObserver(layout).observe(el);

  return {
    update(v) {
      if (!v) return;
      const apps = v.apps || [];
      count = apps.length;
      el.classList.toggle("kompakt", !!v.compact);
      grid.replaceChildren(...apps.map((a) => tile(a)));
      empty.hidden = apps.length > 0;
      if (!v.configured) empty.textContent = role === "tafel" ? "Die Zentrale ist noch nicht eingerichtet." : "Noch keine Apps.";
      else if (!v.reachable) empty.textContent = "Die Zentrale ist gerade nicht erreichbar.";
      else empty.textContent = "Gerade sind keine Apps freigegeben.";
      layout();
    },
  };
}

function teacherView(el, ctx) {
  const address = h("input", {
    placeholder: "z. B. zentrale.local oder 192.168.1.20:8000", maxlength: "300",
    "aria-label": "Adresse der Zentrale", autocapitalize: "off", spellcheck: "false", inputmode: "url",
  });
  const save = h("button", { class: "primary", type: "submit" }, "Verbinden");
  const status = h("p", { class: "schulapps-status small-text", role: "status" });
  const refresh = h("button", { type: "button", class: "small ghost", onclick: () => ctx.action("refresh") }, "Neu laden");
  const compact = h("input", { type: "checkbox", onchange: (e) => ctx.action("compact", { on: e.target.checked }) });
  const list = h("ul", { class: "schulapps-verwaltung" });
  let typing = false;
  address.addEventListener("input", () => (typing = true));

  el.append(
    h("form", { class: "schulapps-form", onsubmit: (e) => {
      e.preventDefault();
      typing = false;
      ctx.action("address", { address: address.value });
    } },
    h("label", { class: "small-text" }, "Adresse der Zentrale im Schulnetz"),
    h("div", { class: "row" }, address, save),
    h("p", { class: "small-text muted" }, "Ohne Angabe gelten http:// und Port 8000. Die Adresse gilt für alle Tafeln dieses Servers."),
    ),
    h("div", { class: "row" }, status, refresh),
    h("label", { class: "inline" }, compact, " Nur Symbole zeigen (ohne Namen)"),
    list,
  );

  return {
    update(v) {
      if (!v) return;
      const st = v.status || {};
      if (!typing && document.activeElement !== address) address.value = st.address || "";
      compact.checked = !!v.compact;
      refresh.hidden = !st.address;
      status.classList.toggle("fehler", !!st.error);
      if (!st.address) status.textContent = "Noch keine Zentrale eingetragen.";
      else if (st.loading) status.textContent = "Verbinde …";
      else if (st.error) status.textContent = st.error;
      else status.textContent = `Verbunden${st.name ? ` mit „${st.name}“` : ""}: ${v.apps.length} ${v.apps.length === 1 ? "App" : "Apps"} freigegeben.`;
      list.replaceChildren(
        ...(v.apps || []).map((a) => {
          const vis = h("input", { type: "checkbox", title: "Auf Tafel und Schülergeräten zeigen", "aria-label": `${a.name} zeigen`,
            onchange: (e) => ctx.action("visible", { id: a.id, on: e.target.checked }) });
          vis.checked = a.visible;
          return h("li", { class: `schulapps-zeile${a.visible ? "" : " verborgen"}` },
            h("label", { class: "inline" }, vis,
              h("span", { class: "schulapps-symbol", "aria-hidden": "true" }, symbolOf(a)),
              h("span", {}, a.name, a.ready ? null : h("span", { class: "muted" }, " (startet …)")),
            ),
            h("a", { class: "small-text", href: reachableUrl(a.url), target: "_blank", rel: "noopener noreferrer" }, "öffnen"),
          );
        }),
      );
      if (st.address && st.ok && !v.apps.length) {
        list.append(h("li", { class: "muted small-text" }, "In der Zentrale ist gerade keine App für Schüler freigegeben oder gestartet."));
      }
    },
  };
}

export function mount(el, role, ctx) {
  el.classList.add("schulapps", `schulapps-${role}`);
  if (role === "lehrkraft") return teacherView(el, ctx);
  return tilesView(el, role);
}
