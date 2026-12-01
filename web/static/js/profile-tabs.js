// profileTabs son las pestañas Historias / Favoritas del perfil público (AuthorPage en
// internal/stories/author.templ). Las dos listas ya vienen en la página; sin JS, cada pestaña
// es un enlace a ?tab= y el servidor muestra la que toca. Con JS, se cambia sin pedir nada y
// la URL se actualiza para que recargar o compartir la página abra la misma pestaña.
document.addEventListener("alpine:init", () => {
  Alpine.data("profileTabs", (initial) => ({
    tab: initial,

    show(name, href) {
      if (this.tab === name) return;
      this.tab = name;
      history.replaceState(history.state, "", href);
    },
  }));
});
