// favoriteButton es el botón de favorita (FavoriteButton en internal/library/library.templ).
// Hace una actualización optimista: al enviar, el botón y su contador cambian al momento, sin
// esperar al servidor.
//
// No hace falta deshacerla cuando el servidor responde: htmx sustituye el formulario por el
// botón en su estado real, y htmx 4 también hace el intercambio con las respuestas 4xx/5xx, en
// las que el servidor devuelve el estado anterior con el mensaje de error. Solo se deshace aquí
// si la petición no llega a tener respuesta (sin conexión, tiempo agotado): htmx:error sin
// intercambio.
//
// Sin JS, el formulario se envía normal y la página vuelve a cargarse con el estado nuevo.
document.addEventListener("alpine:init", () => {
  Alpine.data("favoriteButton", () => ({
    on: false, // es favorita
    count: -1, // lectores que la tienen en favoritas; negativo si no se sabe (no se muestra)
    failed: false, // la petición no llegó al servidor

    init() {
      const data = this.$root.dataset;
      this.on = data.favorite === "true";
      this.count = Number(data.count);
      // htmx lanza los eventos en el elemento que hace la petición: el propio formulario.
      this.$root.addEventListener("htmx:before:request", () => {
        this.failed = false;
        this.toggle();
      });
      this.$root.addEventListener("htmx:error", () => {
        // Si htmx ya puso la respuesta del servidor en su lugar, este formulario ya no está.
        if (!this.$root.isConnected) return;
        this.toggle();
        this.failed = true;
      });
    },

    toggle() {
      this.on = !this.on;
      if (this.count >= 0) this.count += this.on ? 1 : -1;
    },

    get label() {
      return this.on ? "Favorita" : "Marcar como favorita";
    },

    get title() {
      return this.on ? "Quitar de mis favoritas" : "Marcar como favorita";
    },

    get countLabel() {
      return `${this.count} lectores la marcaron como favorita`;
    },
  }));
});
