// Farbschema sofort beim Laden setzen (vor dem ersten Zeichnen), damit die
// Seite nicht kurz hell aufblitzt. Klassisches Skript im <head>; die
// Umschaltung selbst steckt in /js/farbschema.js.
(function () {
  var tafel = location.pathname.indexOf("/tafel") === 0;
  var wahl = null;
  try {
    wahl = localStorage.getItem(tafel ? "dlb-farbschema-tafel" : "dlb-farbschema");
  } catch (e) {
    // Ohne localStorage (z. B. gesperrt) gilt der Standard.
  }
  if (wahl !== "hell" && wahl !== "dunkel" && wahl !== "auto") wahl = tafel ? "dunkel" : "auto";
  document.documentElement.setAttribute("data-farbschema", wahl);
})();
