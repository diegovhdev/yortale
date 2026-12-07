// followButton es el botón para seguir a un usuario en su perfil (FollowBox en
// internal/follows/follows.templ). Hace una actualización optimista: al enviar, el botón y el
// número de seguidores cambian al momento, sin esperar al servidor.
//
// Como en favorite-button.js, no hace falta deshacerla cuando el servidor responde: htmx sustituye
// el formulario por el bloque en su estado real, también con las respuestas 4xx/5xx, en las que el
// servidor devuelve el estado anterior con el mensaje de error. Solo se deshace aquí si la
// petición no llega a tener respuesta (sin conexión, tiempo agotado): htmx:error sin intercambio.
//
// label, title y countLabel deben coincidir con buttonLabel, buttonTitle y FollowersLabel de
// internal/follows/follows.go, que dibujan el mismo texto en el servidor.
//
// Sin JS, el formulario se envía normal y el perfil vuelve a cargarse con el estado nuevo.
document.addEventListener("alpine:init", () => {
  Alpine.data("followButton", () => ({
    on: false, // quien mira ya le sigue
    count: -1, // seguidores; negativo si no se sabe (no se muestra)
    username: "",
    failed: false, // la petición no llegó al servidor

    init() {
      const data = this.$root.dataset;
      this.on = data.following === "true";
      this.count = Number(data.count);
      this.username = data.username;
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
      return this.on ? "Siguiendo" : "Seguir";
    },

    get title() {
      return (this.on ? "Dejar de seguir a @" : "Seguir a @") + this.username;
    },

    get countLabel() {
      return this.count === 1 ? "1 seguidor" : `${this.count} seguidores`;
    },
  }));
});
