// userMenu es la pestaña de la cuenta en la cabecera (userMenu en web/components/layout.templ).
// El menú es un <details>, que el navegador abre y cierra solo; esto añade lo que no hace por sí
// mismo: cerrarlo al pulsar fuera y con Escape, devolviendo el foco a la pestaña.
document.addEventListener("alpine:init", () => {
  Alpine.data("userMenu", () => ({
    open: false,

    close() {
      if (!this.open) return;
      const toggle = this.$refs.toggle; // antes de cambiar el estado
      this.open = false;
      toggle.focus();
    },
  }));
});
