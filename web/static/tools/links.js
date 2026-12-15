// Frontend von „Links“: Die Lehrkraft trägt Links ein, die Tafel zeigt sie
// als Liste, mit QR-Codes oder einen Link groß, Schüler tippen sie an.
// Es wird nichts von den verlinkten Seiten geladen (keine Vorschau, keine
// Favicons). Die QR-Codes kommen als Bild vom eigenen Server.
import { abschnitt, h, kurz } from "/js/client.js";

const STYLES = [
  ["liste", "Liste"],
  ["qr", "Liste mit QR-Codes"],
  ["einzeln", "Ein Link groß mit QR-Code"],
];

/**
 * Adresse zum Lesen und Abtippen: https:// fällt weg (Browser ergänzen es
 * selbst), http:// bleibt stehen, sonst fänden Browser die Seite nicht.
 */
export function displayUrl(url) {
  let s = url.replace(/^https:\/\//i, "");
  if (/^[^/]+\/$/.test(s)) s = s.slice(0, -1);
  return s;
}

/** Adresse als Text, der nach / und ? umbrechen darf statt mitten im Wort. */
function urlText(text) {
  const out = [];
  for (const part of text.split(/(?<=[/?&])/)) out.push(part, h("wbr"));
  out.pop();
  return out;
}

/**
 * Prüft eine Adresse wie der Server (links.Normalize) und liefert sie mit
 * Protokoll zurück; bei Fehlern wirft sie eine verständliche Meldung.
 */
export function normalize(raw) {
  let s = raw.trim();
  if (!s) throw new Error("Bitte eine Adresse eingeben.");
  if (/\s/.test(s)) throw new Error("Die Adresse darf keine Leerzeichen enthalten.");
  if (!s.includes("://")) s = "https://" + s;
  let u;
  try {
    u = new URL(s);
  } catch {
    throw new Error("Das ist keine gültige Adresse.");
  }
  if (u.protocol !== "http:" && u.protocol !== "https:") throw new Error("Nur Adressen mit http:// oder https:// sind erlaubt.");
  if (!u.hostname) throw new Error("In der Adresse fehlt der Server, z. B. schule.example.");
  if (u.username || u.password) throw new Error("Benutzername oder Passwort gehören nicht in einen geteilten Link.");
  return s;
}

/** Selbst gezeichnetes Pfeilsymbol „öffnet in neuem Tab“. */
function openIcon() {
  const NS = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(NS, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("class", "links-pfeil");
  svg.setAttribute("aria-hidden", "true");
  for (const d of ["M14 4h6v6", "M20 4l-9 9", "M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"]) {
    const p = document.createElementNS(NS, "path");
    p.setAttribute("d", d);
    svg.append(p);
  }
  return svg;
}

function boardView(el) {
  const list = h("ul", { class: "links-liste" });
  const empty = h("p", { class: "links-leer" }, "Noch keine Links.");
  el.append(list, empty);
  return {
    update(v) {
      if (!v) return;
      el.dataset.style = v.style;
      const links = v.links || [];
      empty.hidden = links.length > 0;
      list.replaceChildren(
        ...links.map((l) => {
          const text = h("div", { class: "links-text" },
            l.title ? h("span", { class: "links-titel" }, l.title) : null,
            h("span", { class: "links-adresse" }, urlText(displayUrl(l.url))),
          );
          const qr = l.qr ? h("img", { class: "links-qr", src: l.qr, alt: `QR-Code für ${l.title || displayUrl(l.url)}`, width: "320", height: "320" }) : null;
          return h("li", { class: "links-eintrag" }, qr, text);
        }),
      );
    },
  };
}

function studentView(el) {
  const list = h("ul", { class: "links-liste" });
  const empty = h("p", { class: "links-leer" }, "Noch keine Links.");
  el.append(list, empty);
  return {
    update(v) {
      if (!v) return;
      const links = v.links || [];
      empty.hidden = links.length > 0;
      list.replaceChildren(
        ...links.map((l) =>
          h("li", {},
            h("a", { class: "links-knopf", href: l.url, target: "_blank", rel: "noopener noreferrer" },
              h("span", { class: "links-text" },
                h("span", { class: "links-titel" }, l.title || urlText(displayUrl(l.url))),
                l.title ? h("span", { class: "links-adresse" }, urlText(displayUrl(l.url))) : null,
              ),
              openIcon(),
            ),
          ),
        ),
      );
    },
  };
}

function teacherView(el, ctx) {
  let editing = 0; // ID des Links, der gerade bearbeitet wird
  let view = { links: [] };
  const title = h("input", { placeholder: "Titel (optional), z. B. Wochenplan", maxlength: "80", "aria-label": "Titel" });
  const url = h("input", {
    placeholder: "Adresse, z. B. schule.example/plan oder http://192.168.1.50:3000",
    maxlength: "2000", "aria-label": "Adresse", autocapitalize: "off", spellcheck: "false", inputmode: "url",
  });
  const submit = h("button", { class: "primary", type: "submit" }, "Hinzufügen");
  const cancel = h("button", { type: "button", class: "ghost", hidden: true, onclick: () => stopEdit() }, "Abbrechen");
  const style = h("select", { "aria-label": "Darstellung auf der Tafel", onchange: () => ctx.action("style", { style: style.value }) },
    ...STYLES.map(([v, l]) => h("option", { value: v }, l)));
  const list = h("ul", { class: "links-verwaltung" });
  const problem = h("p", { class: "links-fehler small-text", role: "alert", hidden: true });
  url.addEventListener("input", () => (problem.hidden = true));

  function stopEdit() {
    editing = 0;
    title.value = "";
    url.value = "";
    submit.textContent = "Hinzufügen";
    cancel.hidden = true;
    problem.hidden = true;
    render();
  }

  function save(e) {
    e.preventDefault();
    try {
      normalize(url.value);
    } catch (err) {
      problem.textContent = err.message;
      problem.hidden = false;
      return url.focus();
    }
    const data = { title: title.value, url: url.value };
    if (editing) ctx.action("edit", { id: editing, ...data });
    else ctx.action("add", data);
    stopEdit();
    url.focus();
  }

  function render() {
    const links = view.links || [];
    const single = view.style === "einzeln";
    list.replaceChildren(
      ...links.map((l, i) => {
        const vis = h("input", { type: "checkbox", title: "Für Schüler und Tafel sichtbar", "aria-label": "sichtbar",
          onchange: (e) => ctx.action("visible", { id: l.id, on: e.target.checked }) });
        vis.checked = l.visible;
        const pick = single
          ? h("button", { type: "button", class: `small${view.focus === l.id ? " active" : ""}`, title: "Diesen Link groß auf der Tafel zeigen",
            disabled: !l.visible, onclick: () => ctx.action("focus", { id: l.id }) }, "groß")
          : null;
        return h("li", { class: `links-zeile${l.visible ? "" : " verborgen"}${editing === l.id ? " bearbeitet" : ""}` },
          vis,
          h("div", { class: "links-text" },
            l.title ? h("span", { class: "links-titel" }, l.title) : null,
            h("span", { class: "links-adresse" }, urlText(l.url)),
          ),
          h("div", { class: "links-knoepfe" },
            pick,
            h("button", { type: "button", class: "small ghost", title: "nach oben", "aria-label": "nach oben", disabled: i === 0, onclick: () => ctx.action("move", { id: l.id, dir: -1 }) }, "↑"),
            h("button", { type: "button", class: "small ghost", title: "nach unten", "aria-label": "nach unten", disabled: i === links.length - 1, onclick: () => ctx.action("move", { id: l.id, dir: 1 }) }, "↓"),
            h("button", { type: "button", class: "small ghost", title: "bearbeiten", onclick: () => {
              editing = l.id;
              title.value = l.title;
              url.value = l.url;
              submit.textContent = "Speichern";
              cancel.hidden = false;
              render();
              url.focus();
            } }, "Bearbeiten"),
            h("button", { type: "button", class: "small danger", title: "Link löschen", "aria-label": "Link löschen", onclick: () => {
              if (editing === l.id) stopEdit();
              ctx.action("remove", { id: l.id });
            } }, "✕"),
          ),
        );
      }),
    );
    if (!links.length) list.append(h("li", { class: "muted small-text" }, "Noch keine Links eingetragen."));
  }

  el.append(
    h("form", { class: "links-form", onsubmit: save }, title, url, problem,
      h("p", { class: "small-text muted" }, "Ohne Angabe wird https:// ergänzt. Für Apps im Schulnetz ohne Verschlüsselung http:// davor schreiben."),
      h("div", { class: "row" }, submit, cancel),
    ),
    list,
  );
  const darstellung = abschnitt("darstellung", h("label", { class: "inline" }, "Auf der Tafel ", style));
  el.replaceChildren(abschnitt("inhalt", ...el.childNodes), darstellung);

  return {
    update(v) {
      if (!v) return;
      view = v;
      style.value = v.style;
      kurz(darstellung, style.selectedOptions[0]?.textContent || "");
      if (editing && !v.links.some((l) => l.id === editing)) stopEdit();
      render();
    },
  };
}

export function mount(el, role, ctx) {
  el.classList.add("links", `links-${role}`);
  if (role === "lehrkraft") return teacherView(el, ctx);
  if (role === "schueler") return studentView(el);
  return boardView(el);
}
