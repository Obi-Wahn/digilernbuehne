// Frontend von „Beitreten (QR-Code)“: QR-Code zum Raum, darunter Adresse
// des Servers und Raumcode. Das Bild erzeugt der Server (/qr.png).
import { abschnitt, formatCode, h, onRoomInfo, roomInfo } from "/js/client.js";

/**
 * Adresse zum Abtippen, z. B. "http://192.168.1.20:8080". Das Protokoll
 * bleibt dabei, sonst ergänzen manche Browser https:// und finden den
 * Server nicht.
 */
export function shortAddress(joinUrl) {
  try {
    const u = new URL(joinUrl);
    const path = u.pathname.replace(/\/schueler$/, "").replace(/\/$/, "");
    return `${u.protocol}//${u.host}${path}`;
  } catch {
    return "";
  }
}

function boardView(el) {
  const img = h("img", { class: "beitreten-qr", alt: "QR-Code zum Beitreten", width: "512", height: "512" });
  const address = h("p", { class: "beitreten-adresse" });
  const code = h("p", { class: "beitreten-code" });
  const addressRow = h("div", { class: "beitreten-zeile" }, h("span", { class: "beitreten-label" }, "Adresse"), address);
  const codeRow = h("div", { class: "beitreten-zeile" }, h("span", { class: "beitreten-label" }, "Raumcode"), code);
  const info = h("div", { class: "beitreten-info" }, addressRow, codeRow);
  el.append(h("div", { class: "beitreten-qr-box" }, img), info);

  function fill(r) {
    if (!r.code) return;
    const src = `/qr.png?raum=${encodeURIComponent(r.code)}`;
    if (img.getAttribute("src") !== src) img.src = src;
    address.textContent = shortAddress(r.joinUrl);
    code.textContent = formatCode(r.code);
  }
  fill(roomInfo());
  const off = onRoomInfo(fill);

  return {
    update(v) {
      if (!v) return;
      addressRow.hidden = !v.adresse;
      codeRow.hidden = !v.code;
      info.hidden = !v.adresse && !v.code;
      el.classList.toggle("nur-qr", info.hidden);
    },
    destroy: off,
  };
}

function teacherView(el, ctx) {
  const box = (field, label) => {
    const input = h("input", { type: "checkbox", onchange: (e) => ctx.action("zeige", { field, on: e.target.checked }) });
    darstellung.lastElementChild.append(h("label", { class: "inline" }, input, " ", label));
    return input;
  };
  // Nur Darstellung: dann gleich offen.
  const darstellung = abschnitt("darstellung");
  darstellung.open = true;
  el.append(darstellung);
  const address = box("adresse", "Adresse unter dem QR-Code zeigen");
  const code = box("code", "Raumcode unter dem QR-Code zeigen");
  return {
    update(v) {
      if (!v) return;
      address.checked = v.adresse;
      code.checked = v.code;
    },
  };
}

export function mount(el, role, ctx) {
  el.classList.add("beitreten", `beitreten-${role}`);
  if (role === "lehrkraft") return teacherView(el, ctx);
  return boardView(el);
}
