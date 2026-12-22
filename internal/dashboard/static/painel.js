// Painel finAi (ADR 0018): só conforto. Sem este script tudo funciona (filtros com o botão
// Aplicar; no arquivo, todas as abas aparecem em sequência).
(function () {
  "use strict";
  document.body.classList.add("js");

  // filtros: aplicar ao trocar
  var form = document.querySelector("form.filters");
  if (form) {
    form.addEventListener("change", function () { form.submit(); });
  }

  // arquivo: trocar de aba sem servidor
  if (document.body.classList.contains("file")) {
    var panels = document.querySelectorAll(".tabpanel");
    var links = document.querySelectorAll(".tabs a");
    var show = function (id) {
      var found = false;
      // os painéis são "aba-<id>": o #<id> não é âncora e a página não rola
      panels.forEach(function (p) { var on = p.id === "aba-" + id; p.classList.toggle("on", on); found = found || on; });
      if (!found && panels.length) { panels[0].classList.add("on"); id = panels[0].id.slice(4); }
      links.forEach(function (a) {
        if (a.getAttribute("href") === "#" + id) { a.setAttribute("aria-current", "page"); } else { a.removeAttribute("aria-current"); }
      });
    };
    var go = function () { show(location.hash.slice(1)); window.scrollTo(0, 0); };
    window.addEventListener("hashchange", go);
    go();
  }
})();
