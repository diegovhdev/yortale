// commentsVisible decide si la primera página de comentarios pregunta ahora si hay comentarios
// nuevos (newPoller en internal/comments/comments.templ, que la llama desde el filtro de
// hx-trigger). Solo pregunta cuando alguien puede ver el aviso: la pestaña está a la vista y la
// sección de comentarios entra en la pantalla. Así una pestaña olvidada o un lector que sigue
// en el texto del capítulo no hacen peticiones.
//
// No hace falta esperar a que el lector deje de escribir: el aviso solo se añade encima de la
// lista, y los comentarios no cambian hasta que pulsa «Mostrar».
function commentsVisible(poller) {
  if (document.visibilityState !== "visible") return false;
  const section = poller.closest("#comments") ?? poller.parentElement;
  const rect = section.getBoundingClientRect();
  return rect.bottom > 0 && rect.top < window.innerHeight;
}
