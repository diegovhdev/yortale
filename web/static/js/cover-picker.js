// coverPicker es el campo de portada del formulario de historia (coverPicker en
// internal/stories/cover.templ). Muestra la imagen elegida antes de subirla y descarta al
// momento las que pesan demasiado o no son JPG, PNG ni WebP; el servidor vuelve a comprobarlo.
//
// El campo de archivo no lleva directivas de Alpine porque tiene hx-preserve: cuando htmx
// vuelve a dibujar el formulario con errores, mueve ese mismo elemento (con la imagen aún
// elegida) al formulario nuevo. Por eso el componente lo busca en el DOM y escucha sus cambios
// desde el fieldset.
document.addEventListener("alpine:init", () => {
  const types = ["image/jpeg", "image/png", "image/webp"];
  const mb = (bytes) => (bytes / 1048576).toLocaleString("es", { maximumFractionDigits: 1 });

  Alpine.data("coverPicker", () => ({
    preview: null, // URL temporal (blob:) de la imagen elegida
    problem: "",
    hasCurrent: false, // la historia ya tiene portada
    removed: false, // «Quitar la portada actual» marcado
    maxBytes: 0,

    init() {
      const data = this.$root.dataset;
      this.maxBytes = Number(data.maxBytes);
      this.hasCurrent = data.current === "true";
      this.removed = data.removed === "true";
      // Se espera a que htmx termine de devolver el campo conservado a su sitio.
      setTimeout(() => {
        const input = this.input();
        // Si el servidor rechazó la imagen, se descarta para no reenviar la misma.
        if (data.error === "true" && input) input.value = "";
        this.show(input);
      });
    },

    destroy() {
      this.revoke();
    },

    input() {
      return this.$root.querySelector('input[type="file"]');
    },

    changed(event) {
      if (event.target.type === "file") this.show(event.target);
    },

    show(input) {
      this.revoke();
      this.problem = "";
      const file = input?.files?.[0];
      if (!file) return;
      if (!types.includes(file.type)) {
        this.problem = "La portada debe ser una imagen JPG, PNG o WebP.";
      } else if (file.size > this.maxBytes) {
        this.problem = `La imagen pesa ${mb(file.size)} MB y el máximo es ${mb(this.maxBytes)} MB. Elige una más ligera.`;
      }
      if (this.problem) {
        input.value = "";
        return;
      }
      this.preview = URL.createObjectURL(file);
    },

    clear() {
      const input = this.input();
      if (input) input.value = "";
      this.show(input);
    },

    revoke() {
      if (this.preview) URL.revokeObjectURL(this.preview);
      this.preview = null;
    },
  }));
});
