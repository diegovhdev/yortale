// Componente de Alpine.js para las fechas de los comentarios (Article en
// internal/comments/comments.templ): cambia «02/12/2026 15:04» por «hace 5 minutos», «ayer»
// o «3 de noviembre», y deja la fecha exacta en el title (al pasar el ratón). Lee la fecha
// del atributo datetime del <time>, que va en UTC, así que el title sale en la zona horaria
// del lector, no en la del servidor.
//
// Sin JS se ve la fecha exacta que dibuja el servidor. Un único temporizador avisa a todas
// las fechas cada minuto (evento relative-time-tick) para que «hace un momento» avance sin
// recargar.

document.addEventListener("alpine:init", () => {
  const lang = document.documentElement.lang || "es";
  const relative = new Intl.RelativeTimeFormat(lang, { numeric: "auto" });
  const minute = 60 * 1000;
  const hour = 60 * minute;
  const day = 24 * hour;

  const startOfDay = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate());

  // format da el texto para una fecha: relativo durante la primera semana y luego la fecha,
  // con el año solo si no es el actual. Las horas solo valen para hoy; lo de antes va por días
  // de calendario, no por bloques de 24 h: algo de anoche a las 23:00 es «ayer», aunque hayan
  // pasado pocas horas. Math.round absorbe el día de 23 o 25 h de los cambios de hora.
  function format(date, now) {
    const ago = now - date;
    if (ago < minute) return "hace un momento"; // también si el reloj del lector va atrasado
    if (ago < hour) return relative.format(-Math.floor(ago / minute), "minute");
    const days = Math.round((startOfDay(now) - startOfDay(date)) / day);
    if (days === 0) return relative.format(-Math.floor(ago / hour), "hour");
    if (days < 7) return relative.format(-days, "day");
    const options = { day: "numeric", month: "long" };
    if (date.getFullYear() !== now.getFullYear()) options.year = "numeric";
    return date.toLocaleDateString(lang, options);
  }

  const exact = new Intl.DateTimeFormat(lang, { dateStyle: "long", timeStyle: "short" });

  Alpine.data("relativeTime", () => ({
    label: "",
    title: "",

    init() {
      this.date = new Date(this.$el.getAttribute("datetime"));
      if (Number.isNaN(this.date.getTime())) return; // se queda la fecha del servidor
      this.title = exact.format(this.date);
      this.update();
    },

    update() {
      if (this.title) this.label = format(this.date, new Date());
    },
  }));

  setInterval(() => window.dispatchEvent(new Event("relative-time-tick")), minute);
});
