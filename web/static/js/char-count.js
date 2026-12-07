// Componente de Alpine.js para el texto de un comentario (FormFragment en
// internal/comments/comments.templ): cuenta los caracteres mientras se escribe y avisa
// cuando quedan pocos. El máximo llega en data-max (maxBodyRunes).
//
// Cuenta como validateBody en Go: sin los espacios del principio y del final, y por
// caracteres (code points, las runas de Go), no por unidades UTF-16, para que un emoji
// cuente uno. El servidor valida lo mismo, así que sin JS el lector ve el error al enviar;
// el contador solo se dibuja con JS (template x-if).

document.addEventListener("alpine:init", () => {
  Alpine.data("charCount", () => ({
    chars: 0,
    max: 0,

    init() {
      this.max = Number(this.$el.dataset.max);
    },

    count(text) {
      this.chars = [...text.trim()].length;
    },

    // near: queda menos de un 10 % del máximo. Solo entonces se anuncia a los lectores de
    // pantalla (aria-live), para no leer el número a cada tecla.
    get near() {
      return this.chars >= this.max * 0.9;
    },

    get label() {
      const base = `${this.chars} / ${this.max}`;
      if (!this.near) return base;
      const left = this.max - this.chars;
      if (left < 0) return `${base} · sobran ${-left}`;
      return `${base} · ${left === 1 ? "queda 1" : `quedan ${left}`}`;
    },
  }));
});
