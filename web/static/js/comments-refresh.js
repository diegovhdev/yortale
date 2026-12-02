// commentsCanRefresh decide si la primera página de comentarios puede actualizarse ahora
// (refresher en internal/comments/comments.templ, que la llama desde el filtro de hx-trigger).
// Solo cuando se están viendo y sustituirlos no le quita nada al lector:
//   - la pestaña está a la vista y la sección de comentarios entra en la pantalla;
//   - nadie está respondiendo (un <details> abierto) ni editando en el sitio (un formulario
//     dentro del bloque), porque se perdería lo escrito;
//   - el foco no está dentro del bloque (quien navega con teclado lo perdería) ni hay texto
//     seleccionado en él;
//   - no hay otra petición en curso dentro del bloque (editar, borrar, «Cancelar»).
// El formulario para comentar está fuera del bloque, así que escribir ahí no lo detiene.
function commentsCanRefresh(poller) {
  if (document.visibilityState !== "visible") return false;
  const block = poller.closest("#comments-page");
  if (!block) return false;

  const section = block.closest("#comments") ?? block;
  const rect = section.getBoundingClientRect();
  if (rect.bottom <= 0 || rect.top >= window.innerHeight) return false;

  // Los formularios de respuesta están siempre en el bloque, dentro de su <details>: solo
  // cuentan si está abierto. Cualquier otro formulario es una edición en el sitio.
  if (block.querySelector("details[open], form:not(.comment-reply form), .htmx-request")) return false;
  if (block.contains(document.activeElement)) return false;
  const selection = window.getSelection();
  if (selection && !selection.isCollapsed && block.contains(selection.anchorNode)) return false;
  return true;
}
