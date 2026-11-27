// avatarPicker es el formulario de la foto de perfil (AvatarFormFragment en
// internal/auth/profile.templ). Muestra la imagen elegida antes de subirla y descarta al momento
// las que pesan demasiado o no son JPG, PNG ni WebP; el servidor vuelve a comprobarlo.
document.addEventListener("alpine:init", () => {
  const types = ["image/jpeg", "image/png", "image/webp"];
  const mb = (bytes) => (bytes / 1048576).toLocaleString("es", { maximumFractionDigits: 1 });

  Alpine.data("avatarPicker", () => ({
    preview: null, // URL temporal (blob:) de la imagen elegida
    problem: "",
    maxBytes: 0,

    init() {
      this.maxBytes = Number(this.$root.dataset.maxBytes);
    },

    destroy() {
      this.revoke();
    },

    changed(event) {
      const input = event.target;
      this.revoke();
      this.problem = "";
      const file = input.files?.[0];
      if (!file) return;
      if (!types.includes(file.type)) {
        this.problem = "Elige una imagen JPG, PNG o WebP.";
      } else if (file.size > this.maxBytes) {
        this.problem = `La imagen pesa ${mb(file.size)} MB y el máximo es ${mb(this.maxBytes)} MB. Elige una más ligera.`;
      }
      if (this.problem) {
        input.value = "";
        return;
      }
      this.preview = URL.createObjectURL(file);
    },

    revoke() {
      if (this.preview) URL.revokeObjectURL(this.preview);
      this.preview = null;
    },
  }));
});
