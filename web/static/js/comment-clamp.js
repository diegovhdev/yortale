// Componente de Alpine.js para los comentarios largos (Article en
// internal/comments/comments.templ): los recorta a --clamp-lines líneas (app.css) con un
// degradado al final y pone «Ver más» / «Ver menos». Todo el texto ya está en la página; el
// botón solo cambia la altura.
//
// Sin JS el comentario se ve entero: el recorte lo pone este componente (clase .clamp), y el
// botón solo se dibuja con JS (template x-if). Los lectores de pantalla leen el texto completo
// aunque esté recortado, porque solo se limita la altura.

document.addEventListener("alpine:init", () => {
  // minHidden: solo se recorta si quedan ocultas al menos estas líneas. Un «Ver más» que
  // enseña una línea más molesta más de lo que ayuda. Va aquí dentro y no suelta en el script
  // para no ocupar un nombre global.
  const minHidden = 3;

  Alpine.data("commentClamp", () => ({
    long: false, // el texto pasa del límite: se recorta y lleva botón
    open: false, // desplegado por el lector
    animate: false, // la altura se anima; no en el primer recorte, al cargar la página

    init() {
      // Un enlace directo al comentario (#comment-123) lo abre ya desplegado.
      this.open = location.hash === "#" + this.$root.id;
      this.measure();
      // Al cambiar el ancho (girar el móvil, redimensionar) puede pasar a caber o dejar de caber.
      this.observer = new ResizeObserver(() => this.measure());
      this.observer.observe(this.$refs.body);
      requestAnimationFrame(() => (this.animate = true));
    },

    destroy() {
      this.observer?.disconnect();
    },

    // scrollHeight es la altura del texto completo, también mientras está recortado.
    measure() {
      const body = this.$refs.body;
      const style = getComputedStyle(body);
      const lines = Number(style.getPropertyValue("--clamp-lines")) || 10;
      let lineHeight = parseFloat(style.lineHeight);
      if (Number.isNaN(lineHeight)) lineHeight = parseFloat(style.fontSize) * 1.2; // «normal»
      this.long = body.scrollHeight > lineHeight * (lines + minHidden - 0.5);
    },

    // Al plegarlo, si el principio del comentario quedó por encima de la pantalla (o bajo la
    // cabecera fija, que es su scroll-margin-top), la vista vuelve a él para no dejar al lector
    // perdido más abajo.
    toggle() {
      this.open = !this.open;
      if (this.open) return;
      const margin = parseFloat(getComputedStyle(this.$root).scrollMarginTop) || 0;
      if (this.$root.getBoundingClientRect().top < margin) {
        this.$root.scrollIntoView({ block: "start" });
      }
    },
  }));
});
