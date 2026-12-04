#!/usr/bin/env python3
"""Genera los diagramas SVG del informe (docs/informe/diagramas).

Uso:  python3 docs/informe/fuentes/diagramas.py

Los diagramas se dibujan con coordenadas fijas: si cambia un caso de uso o una tabla, hay que
ajustar aquí su posición. Tema claro, pensado para imprimir. Los anchos están pensados para la
página: unos 830 px los que van en una página vertical y unos 1000 px los que van en una
horizontal, para que el texto no quede por debajo de 8 pt.
"""
import math
import os

SALIDA = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "diagramas")
FUENTE = "Calibri, Carlito, Arial, sans-serif"

# Paleta (tema claro, derivada de la de la aplicación).
TEXTO = "#2b231d"
TENUE = "#6b5a4b"
LINEA = "#4a3f36"
CORAL = "#c2562d"
MALVA = "#7b4f96"
CU_RELLENO = "#fff4ec"
SIS_RELLENO = "#fcfaf8"
SIS_BORDE = "#8c7b6b"
CAB_TABLA = "#fde4d8"
CAB_REF = "#efe9e4"
NODO = "#faf6f2"
NODO_BORDE = "#6b5a4b"


def esc(s):
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


def ancho_texto(s, tam):
    """Ancho aproximado de un texto en Calibri."""
    estrechas = sum(1 for c in s if c in "iljtfr.,:;'|!() ")
    anchas = sum(1 for c in s if c in "mwMW@")
    normales = len(s) - estrechas - anchas
    return tam * (0.52 * normales + 0.30 * estrechas + 0.80 * anchas)


class SVG:
    def __init__(self, ancho, alto, titulo, descripcion):
        self.ancho, self.alto = ancho, alto
        self.titulo, self.descripcion = titulo, descripcion
        self.capas = {"fondo": [], "lineas": [], "formas": [], "etiquetas": []}

    def add(self, capa, x):
        self.capas[capa].append(x)

    def texto(self, x, y, s, tam=15, peso=None, anclaje="middle", color=TEXTO, capa="formas", estilo=None):
        extra = f' font-weight="{peso}"' if peso else ""
        extra += f' font-style="{estilo}"' if estilo else ""
        self.add(capa, f'<text x="{x:.1f}" y="{y:.1f}" font-size="{tam}" text-anchor="{anclaje}" '
                       f'fill="{color}"{extra}>{esc(s)}</text>')

    def lineas_texto(self, cx, cy, lineas, tam=15, peso=None, color=TEXTO, capa="formas"):
        alto_linea = tam * 1.22
        y0 = cy - (len(lineas) - 1) * alto_linea / 2 + tam * 0.35
        for i, l in enumerate(lineas):
            self.texto(cx, y0 + i * alto_linea, l, tam, peso, color=color, capa=capa)

    def etiqueta(self, x, y, s, tam=13, color=TENUE, fondo="#ffffff"):
        """Texto pequeño sobre un rectángulo de fondo, para que no lo tape una línea."""
        lineas = s.split("\n")
        a = max(ancho_texto(l, tam) for l in lineas) + 8
        h = tam * 1.2 * len(lineas) + 3
        y_top = y - tam * 0.95
        self.add("etiquetas", f'<rect x="{x - a / 2:.1f}" y="{y_top:.1f}" width="{a:.1f}" height="{h:.1f}" '
                              f'rx="3" fill="{fondo}" fill-opacity="0.95"/>')
        for i, l in enumerate(lineas):
            self.texto(x, y + i * tam * 1.2, l, tam, color=color, capa="etiquetas",
                       estilo="italic" if l.startswith("«") else None)

    def guardar(self, nombre):
        os.makedirs(SALIDA, exist_ok=True)
        cuerpo = "\n".join(self.capas["fondo"] + self.capas["lineas"] + self.capas["formas"] + self.capas["etiquetas"])
        svg = f'''<svg xmlns="http://www.w3.org/2000/svg" width="{self.ancho}" height="{self.alto}" viewBox="0 0 {self.ancho} {self.alto}" font-family="{FUENTE}" role="img" aria-labelledby="t d">
<title id="t">{esc(self.titulo)}</title>
<desc id="d">{esc(self.descripcion)}</desc>
<defs>
  <marker id="abierta" viewBox="0 0 12 12" refX="11" refY="6" markerWidth="12" markerHeight="12" markerUnits="userSpaceOnUse" orient="auto">
    <path d="M1 1 L11 6 L1 11" fill="none" stroke="{LINEA}" stroke-width="1.4"/>
  </marker>
  <marker id="llena" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="9" markerHeight="9" markerUnits="userSpaceOnUse" orient="auto">
    <path d="M0 0 L10 5 L0 10 z" fill="{LINEA}"/>
  </marker>
  <marker id="hueca" viewBox="0 0 16 16" refX="15" refY="8" markerWidth="16" markerHeight="16" markerUnits="userSpaceOnUse" orient="auto">
    <path d="M1 1 L15 8 L1 15 z" fill="#ffffff" stroke="{LINEA}" stroke-width="1.4"/>
  </marker>
</defs>
<rect width="{self.ancho}" height="{self.alto}" fill="#ffffff"/>
{cuerpo}
</svg>
'''
        with open(os.path.join(SALIDA, nombre), "w", encoding="utf-8") as f:
            f.write(svg)
        print("escrito", nombre)


# ---------------------------------------------------------------- casos de uso

ANCHO_CU = 830     # ancho de los diagramas de casos de uso (página vertical)
COL_IZQ = 345      # centro de la columna de casos asociados a actores
COL_DER = 680      # centro de la columna de inclusiones y extensiones
ANCHO_OVALO = 250


def actor(svg, x, y, nombre):
    """Monigote UML centrado en (x, y); devuelve el punto del que salen sus líneas."""
    c = f'stroke="{LINEA}" stroke-width="2" stroke-linecap="round"'
    svg.add("formas", f'<circle cx="{x}" cy="{y - 40}" r="11" fill="#ffffff" {c}/>')
    svg.add("formas", f'<path d="M{x} {y - 29} V{y + 4} M{x - 20} {y - 17} H{x + 20} '
                      f'M{x} {y + 4} L{x - 16} {y + 32} M{x} {y + 4} L{x + 16} {y + 32}" fill="none" {c}/>')
    for i, l in enumerate(nombre.split("\n")):
        svg.texto(x, y + 54 + i * 16, l, 15 if i == 0 else 12.5, "700" if i == 0 else None,
                  color=TEXTO if i == 0 else TENUE)
    return (x + 26, y - 12)


class CasoDeUso:
    def __init__(self, svg, cx, cy, texto, ancho=ANCHO_OVALO):
        self.cx, self.cy = cx, cy
        lineas = texto.split("\n")
        self.rx = max(ancho, max(ancho_texto(l, 15) for l in lineas) + 46) / 2
        self.ry = 18 + 9.5 * len(lineas)
        svg.add("formas", f'<ellipse cx="{cx}" cy="{cy}" rx="{self.rx:.1f}" ry="{self.ry}" '
                          f'fill="{CU_RELLENO}" stroke="{CORAL}" stroke-width="1.6"/>')
        svg.lineas_texto(cx, cy, lineas, 15)

    def borde(self, hacia):
        dx, dy = hacia[0] - self.cx, hacia[1] - self.cy
        t = 1 / math.sqrt((dx / self.rx) ** 2 + (dy / self.ry) ** 2)
        return (self.cx + dx * t, self.cy + dy * t)

    def punta(self, lado):
        return (self.cx - self.rx, self.cy) if lado == "izq" else (self.cx + self.rx, self.cy)


def sistema(svg, alto, titulo):
    svg.add("fondo", f'<rect x="130" y="16" width="{ANCHO_CU - 145}" height="{alto - 32}" rx="10" '
                     f'fill="{SIS_RELLENO}" stroke="{SIS_BORDE}" stroke-width="1.5"/>')
    svg.texto(146, 40, titulo, 15, "700", anclaje="start", capa="fondo")


def asociar(svg, origen, cu):
    """Línea continua del actor a la punta izquierda del caso de uso: así no cruza otros óvalos."""
    fin = cu.punta("izq")
    svg.add("lineas", f'<line x1="{origen[0]:.1f}" y1="{origen[1]:.1f}" x2="{fin[0]:.1f}" y2="{fin[1]:.1f}" '
                      f'stroke="{LINEA}" stroke-width="1.3"/>')


def relacion(svg, desde, hasta, rotulo, t=0.5, dy=-5):
    """Flecha punteada «include»/«extend». Sale de la punta del óvalo que mira hacia el otro."""
    if abs(hasta.cx - desde.cx) > desde.rx:
        a = desde.punta("izq" if hasta.cx < desde.cx else "der")
    else:
        a = desde.borde((hasta.cx, hasta.cy))
    b = hasta.borde(a)
    svg.add("lineas", f'<line x1="{a[0]:.1f}" y1="{a[1]:.1f}" x2="{b[0]:.1f}" y2="{b[1]:.1f}" stroke="{LINEA}" '
                      f'stroke-width="1.3" stroke-dasharray="6 4" marker-end="url(#abierta)"/>')
    svg.etiqueta(a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t + dy, rotulo)


def columna(svg, origen, casos, x=COL_IZQ):
    """Dibuja casos de uso (clave, y, texto) en una columna y, si hay actor, los asocia."""
    hechos = {}
    for k, y, texto in casos:
        hechos[k] = CasoDeUso(svg, x, y, texto)
        if origen:
            asociar(svg, origen, hechos[k])
    return hechos


def cu_actores():
    s = SVG(ANCHO_CU, 260, "Actores del sistema y su generalización",
            "Cinco actores: Visitante, Lector, Autor, Moderador y Administrador. Cada uno hereda del "
            "anterior: el Lector del Visitante, el Autor del Lector, el Moderador del Autor y el "
            "Administrador del Moderador.")
    nombres = ["Visitante\n(sin cuenta)", "Lector\n(con sesión)", "Autor\n(usuario que escribe)",
               "Moderador\n(rol moderator)", "Administrador\n(rol admin)"]
    xs = [72, 244, 415, 586, 758]
    y = 110
    for x, n in zip(xs, nombres):
        actor(s, x, y, n)
    for hijo, padre in zip(xs[1:], xs[:-1]):
        s.add("lineas", f'<line x1="{hijo - 36}" y1="{y - 12}" x2="{padre + 36}" y2="{y - 12}" stroke="{LINEA}" '
                        f'stroke-width="1.4" marker-end="url(#hueca)"/>')
        s.etiqueta((hijo + padre) / 2, y - 22, "hereda de", tam=12.5)
    s.texto(ANCHO_CU / 2, 232, "Cada actor puede hacer todo lo del actor al que apunta su flecha, más lo suyo.",
            14, color=TENUE)
    s.guardar("cu-0-actores.svg")


def cu_explorar():
    alto = 560
    s = SVG(ANCHO_CU, alto, "Casos de uso: explorar y descubrir historias",
            "El Visitante explora historias, con extensiones para buscar por texto, filtrar por géneros, "
            "tipo, tags, advertencias y fechas, y ordenar los resultados; también ve las novedades y "
            "las historias de un tag.")
    sistema(s, alto, "YorTale: explorar y descubrir")
    vis = actor(s, 62, 290, "Visitante\n(sin cuenta)")
    cu = columna(s, vis, [("novedades", 105, "Ver las novedades\n(columna lateral)"),
                          ("explorar", 290, "Explorar historias"),
                          ("verTag", 470, "Ver las historias\nde un tag")])
    cu.update(columna(s, None, [("buscar", 90, "Buscar por texto\n(título, sinopsis y tags)"),
                                ("generos", 158, "Filtrar por géneros"),
                                ("tipo", 214, "Filtrar por tipo"),
                                ("tags", 270, "Incluir o excluir tags"),
                                ("advertencias", 340, "Ocultar advertencias\nde contenido"),
                                ("fechas", 420, "Filtrar por fecha de\npublicación o actualización"),
                                ("ordenar", 492, "Ordenar los resultados")], x=COL_DER))
    for k in ["buscar", "generos", "tipo", "tags", "advertencias", "fechas", "ordenar"]:
        relacion(s, cu[k], cu["explorar"], "«extend»", t=0.42)
    s.guardar("cu-1-explorar.svg")


def cu_leer():
    alto = 640
    s = SVG(ANCHO_CU, alto, "Casos de uso: leer y acceder",
            "El Visitante ve una historia, lee capítulos (lo que incluye ver sus comentarios y, con "
            "sesión, registra el progreso), ve perfiles de autor con su número de seguidores y las "
            "favoritas públicas, consulta "
            "términos y privacidad, crea una cuenta e inicia sesión.")
    sistema(s, alto, "YorTale: leer y acceder")
    vis = actor(s, 62, 330, "Visitante\n(sin cuenta)")
    cu = columna(s, vis, [("verHistoria", 90, "Ver una historia"),
                          ("leer", 200, "Leer un capítulo"),
                          ("verPerfil", 340, "Ver el perfil de un autor\n(con sus seguidores)"),
                          ("legal", 432, "Consultar términos\ny privacidad"),
                          ("registrarse", 515, "Crear una cuenta"),
                          ("login", 585, "Iniciar sesión")])
    cu.update(columna(s, None, [("comentarios", 155, "Ver los comentarios"),
                                ("progreso", 245, "Registrar el progreso\nde lectura"),
                                ("favAjenas", 340, "Ver las favoritas públicas\nde un usuario")], x=COL_DER))
    relacion(s, cu["leer"], cu["comentarios"], "«include»", t=0.5)
    relacion(s, cu["progreso"], cu["leer"], "«extend»\ncon sesión", t=0.5, dy=12)
    relacion(s, cu["favAjenas"], cu["verPerfil"], "«extend»")
    s.guardar("cu-2-leer.svg")


def cu_cuenta():
    alto = 560
    s = SVG(ANCHO_CU, alto, "Casos de uso: cuenta",
            "El Lector cierra sesión, edita su perfil, gestiona su foto, cambia su nombre de usuario y "
            "su contraseña; cambiar la contraseña incluye confirmar la actual y cerrar las sesiones de "
            "otros dispositivos.")
    sistema(s, alto, "YorTale: cuenta")
    lec = actor(s, 62, 280, "Lector\n(con sesión)")
    cu = columna(s, lec, [("logout", 90, "Cerrar sesión"),
                          ("perfil", 175, "Editar su perfil\n(nombre y descripción)"),
                          ("foto", 270, "Subir, cambiar o quitar\nsu foto de perfil"),
                          ("username", 365, "Cambiar su nombre\nde usuario"),
                          ("password", 455, "Cambiar su contraseña")])
    cu.update(columna(s, None, [("verificar", 400, "Confirmar la\ncontraseña actual"),
                                ("cerrar", 500, "Cerrar las sesiones\nde otros dispositivos")], x=COL_DER))
    relacion(s, cu["password"], cu["verificar"], "«include»")
    relacion(s, cu["password"], cu["cerrar"], "«include»", dy=18)
    s.guardar("cu-3-cuenta.svg")


def cu_lector():
    alto = 1015
    s = SVG(ANCHO_CU, alto, "Casos de uso: comentarios, biblioteca, seguimiento y notificaciones",
            "El Lector comenta capítulos (responder extiende comentar), edita o borra sus comentarios, "
            "reporta contenido, guarda historias en su biblioteca, marca favoritas y ve su biblioteca, "
            "sus favoritas y su historial, sigue o deja de seguir a autores y ve sus notificaciones; la "
            "biblioteca, seguir leyendo y el historial incluyen calcular los capítulos sin leer, y ver "
            "las notificaciones incluye marcarlas como leídas.")
    sistema(s, alto, "YorTale: comentarios, biblioteca, seguimiento y notificaciones")
    lec = actor(s, 62, 515, "Lector\n(con sesión)")
    cu = columna(s, lec, [("comentar", 85, "Comentar un capítulo"),
                          ("editarCom", 165, "Editar o borrar\nsu comentario"),
                          ("reportar", 255, "Reportar una historia\no un capítulo"),
                          ("guardar", 345, "Añadir o quitar una\nhistoria de su biblioteca"),
                          ("favorita", 435, "Marcar o desmarcar\nuna favorita"),
                          ("verFav", 525, "Ver sus favoritas y elegir\nsi salen en su perfil"),
                          ("biblioteca", 608, "Ver su biblioteca"),
                          ("seguir", 690, "Seguir leyendo desde\nla columna lateral"),
                          ("historial", 780, "Ver las leídas recientemente\nque no sigue"),
                          ("seguirAutor", 868, "Seguir o dejar de seguir\na un autor"),
                          ("notificaciones", 950, "Ver sus notificaciones")])
    cu.update(columna(s, None, [("responder", 85, "Responder a\nun comentario"),
                                ("calcular", 690, "Calcular capítulos\nsin leer y nuevos"),
                                ("marcar", 950, "Marcarlas como leídas")], x=COL_DER))
    relacion(s, cu["responder"], cu["comentar"], "«extend»")
    relacion(s, cu["biblioteca"], cu["calcular"], "«include»", t=0.5, dy=-8)
    relacion(s, cu["seguir"], cu["calcular"], "«include»")
    relacion(s, cu["historial"], cu["calcular"], "«include»", t=0.5, dy=20)
    relacion(s, cu["notificaciones"], cu["marcar"], "«include»")
    s.guardar("cu-4-comentarios-biblioteca.svg")


def cu_escritura():
    alto = 870
    s = SVG(ANCHO_CU, alto, "Casos de uso: escritura",
            "El Autor ve sus historias, crea, edita y borra historias (con géneros, tags, idioma y "
            "advertencias, y opcionalmente portada), escribe, edita, publica, reordena y borra capítulos, "
            "devuelve el último capítulo a borrador y borra comentarios en sus historias.")
    sistema(s, alto, "YorTale: escritura")
    aut = actor(s, 62, 470, "Autor\n(usuario que escribe)")
    cu = columna(s, aut, [("mis", 85, "Ver sus historias\n(también borradores)"),
                          ("crear", 170, "Crear una historia"),
                          ("editar", 285, "Editar una historia"),
                          ("borrar", 365, "Borrar una historia"),
                          ("nuevoCap", 440, "Escribir un capítulo"),
                          ("editarCap", 570, "Editar un capítulo"),
                          ("ordenar", 650, "Reordenar capítulos"),
                          ("borrarCap", 725, "Borrar un capítulo"),
                          ("comentarios", 810, "Borrar comentarios\nen sus historias")])
    cu.update(columna(s, None, [("clasificar", 150, "Elegir géneros, tags,\nidioma y advertencias"),
                                ("portada", 305, "Subir o quitar\nla portada"),
                                ("publicar", 505, "Publicar un capítulo"),
                                ("despublicar", 640, "Devolver el último\ncapítulo a borrador")], x=COL_DER))
    asociar(s, aut, cu["publicar"])
    relacion(s, cu["crear"], cu["clasificar"], "«include»", t=0.5)
    relacion(s, cu["editar"], cu["clasificar"], "«include»", t=0.72, dy=18)
    relacion(s, cu["portada"], cu["crear"], "«extend»", t=0.25, dy=20)
    relacion(s, cu["portada"], cu["editar"], "«extend»", t=0.5)
    relacion(s, cu["publicar"], cu["nuevoCap"], "«extend»", t=0.5, dy=-8)
    relacion(s, cu["publicar"], cu["editarCap"], "«extend»", t=0.5, dy=20)
    relacion(s, cu["despublicar"], cu["editarCap"], "«extend»", t=0.5, dy=-8)
    s.guardar("cu-5-escritura.svg")


def cu_moderacion():
    alto = 1010
    s = SVG(ANCHO_CU, alto, "Casos de uso: moderación y administración",
            "El Lector reporta historias o capítulos. El Moderador revisa la cola de reportes, revisa "
            "historias reportadas, ve historias ocultas, oculta o vuelve a mostrar historias, descarta "
            "reportes, revisa y suspende cuentas, consulta el registro y borra comentarios. El "
            "Administrador cambia roles y gestiona géneros e idiomas. Ocultar, descartar, suspender y "
            "cambiar el rol incluyen registrar la acción.")
    sistema(s, alto, "YorTale: moderación y administración")
    lec = actor(s, 62, 112, "Lector")
    mod = actor(s, 62, 465, "Moderador")
    adm = actor(s, 62, 868, "Administrador")
    cu = columna(s, lec, [("reportar", 100, "Reportar una historia\no un capítulo")])
    cu.update(columna(s, mod, [("cola", 195, "Revisar la cola\nde reportes"),
                               ("ocultas", 275, "Ver y leer\nhistorias ocultas"),
                               ("ocultar", 355, "Ocultar o volver a\nmostrar una historia"),
                               ("descartar", 432, "Descartar reportes"),
                               ("cuenta", 497, "Revisar una cuenta"),
                               ("suspender", 570, "Suspender o reactivar\nuna cuenta"),
                               ("registro", 655, "Consultar el registro\nde moderación"),
                               ("borrarCom", 735, "Borrar cualquier\ncomentario")]))
    cu.update(columna(s, adm, [("roles", 815, "Cambiar el rol\nde una cuenta"),
                               ("generos", 893, "Gestionar géneros"),
                               ("idiomas", 958, "Gestionar idiomas")]))
    cu.update(columna(s, None, [("revisarHist", 195, "Revisar una historia\nreportada"),
                                ("registrar", 570, "Registrar la acción en\nmoderation_actions")], x=COL_DER))
    relacion(s, cu["revisarHist"], cu["cola"], "«extend»")
    for k, t, dy in [("ocultar", 0.5, -8), ("descartar", 0.5, -8), ("suspender", 0.5, -5), ("roles", 0.5, -8)]:
        relacion(s, cu[k], cu["registrar"], "«include»", t=t, dy=dy)
    s.guardar("cu-6-moderacion.svg")


# ---------------------------------------------------------------- modelo relacional

FILA = 26
CABECERA = 34


class Tabla:
    """Caja de una tabla con solo sus claves: filas (clave, columna, tabla referenciada)."""

    def __init__(self, svg, nombre, x, y, filas, ref=False, ancho=None):
        self.x, self.y, self.filas = x, y, filas
        w = ancho_texto(nombre, 16) + 30
        for clave, col, destino in filas:
            w = max(w, 60 + ancho_texto(col, 15) + (ancho_texto("→ " + destino, 14) + 20 if destino else 0) + 14)
        self.w = ancho or w
        self.h = CABECERA + FILA * len(filas)
        borde = ' stroke-dasharray="5 3"' if ref else ""
        svg.add("formas", f'<rect x="{x}" y="{y}" width="{self.w:.1f}" height="{self.h}" rx="6" fill="#ffffff" '
                          f'stroke="{LINEA}" stroke-width="1.4"{borde}/>')
        svg.add("formas", f'<path d="M{x} {y + CABECERA} V{y + 6} Q{x} {y} {x + 6} {y} H{x + self.w - 6:.1f} '
                          f'Q{x + self.w:.1f} {y} {x + self.w:.1f} {y + 6} V{y + CABECERA} Z" '
                          f'fill="{CAB_REF if ref else CAB_TABLA}" stroke="{LINEA}" stroke-width="1.4"{borde}/>')
        svg.texto(x + 12, y + 23, nombre, 16, "700", anclaje="start")
        for i, (clave, col, destino) in enumerate(filas):
            cy = y + CABECERA + FILA * i + 18
            if i:
                svg.add("formas", f'<line x1="{x}" y1="{y + CABECERA + FILA * i}" x2="{x + self.w:.1f}" '
                                  f'y2="{y + CABECERA + FILA * i}" stroke="#e4dcd4" stroke-width="1"/>')
            color = CORAL if clave.startswith("PK") else MALVA
            svg.texto(x + 10, cy, clave, 12, "700", anclaje="start", color=color)
            svg.texto(x + 60, cy, col, 15, "700" if clave.startswith("PK") else None, anclaje="start")
            if destino:
                svg.texto(x + self.w - 10, cy, "→ " + destino, 14, anclaje="end", color=TENUE)

    def fila(self, i):
        """Coordenada y del centro de la fila i."""
        return self.y + CABECERA + FILA * i + FILA / 2

    @property
    def der(self):
        return self.x + self.w

    @property
    def abajo(self):
        return self.y + self.h


NORMAL = {"l": (-1, 0), "r": (1, 0), "t": (0, -1), "b": (0, 1)}


def _pie_de_gallo(svg, p, lado):
    """Extremo «cero o muchos» (o{): pie de gallo pegado a la tabla y un círculo por fuera."""
    nx, ny = NORMAL[lado]
    tx, ty = -ny, nx
    q = (p[0] + nx * 15, p[1] + ny * 15)
    for s in (-9, 0, 9):
        svg.add("formas", f'<line x1="{q[0]:.1f}" y1="{q[1]:.1f}" x2="{p[0] + tx * s:.1f}" y2="{p[1] + ty * s:.1f}" '
                          f'stroke="{LINEA}" stroke-width="1.5"/>')
    c = (p[0] + nx * 22, p[1] + ny * 22)
    svg.add("formas", f'<circle cx="{c[0]:.1f}" cy="{c[1]:.1f}" r="5.5" fill="#ffffff" stroke="{LINEA}" stroke-width="1.5"/>')


def _uno(svg, p, lado, opcional):
    """Extremo «exactamente uno» (||) o «cero o uno» (|o), del lado de la tabla referenciada."""
    nx, ny = NORMAL[lado]
    tx, ty = -ny, nx
    for d in ([8] if opcional else [8, 15]):
        q = (p[0] + nx * d, p[1] + ny * d)
        svg.add("formas", f'<line x1="{q[0] + tx * 8:.1f}" y1="{q[1] + ty * 8:.1f}" x2="{q[0] - tx * 8:.1f}" '
                          f'y2="{q[1] - ty * 8:.1f}" stroke="{LINEA}" stroke-width="1.5"/>')
    if opcional:
        c = (p[0] + nx * 20, p[1] + ny * 20)
        svg.add("formas", f'<circle cx="{c[0]:.1f}" cy="{c[1]:.1f}" r="5.5" fill="#ffffff" stroke="{LINEA}" stroke-width="1.5"/>')


def fk(svg, puntos, lado_padre, lado_hijo, opcional=False):
    """Clave foránea: polilínea de la tabla referenciada (padre) a la que tiene la columna (hijo).

    El padre lleva || (o |o si la columna admite NULL) y el hijo, o{ (cero o muchos)."""
    d = "M" + " L".join(f"{x:.1f} {y:.1f}" for x, y in puntos)
    svg.add("lineas", f'<path d="{d}" fill="none" stroke="{LINEA}" stroke-width="1.5"/>')
    _uno(svg, puntos[0], lado_padre, opcional)
    _pie_de_gallo(svg, puntos[-1], lado_hijo)


ANCHO_MR = 1000    # página horizontal
NOTA_REF = ("Las tablas con borde punteado se describen en la figura de usuarios e historias; aquí solo "
            "aparece su clave primaria.")


def mr_nucleo():
    s = SVG(ANCHO_MR, 500, "Modelo relacional: usuarios, historias y clasificación",
            "Tablas users, sessions, follows, languages, stories, chapters, genres, story_genres, tags y "
            "story_tags, con sus claves primarias y foráneas.")
    users = Tabla(s, "users", 340, 38, [("PK", "id", None)], ancho=160)
    sessions = Tabla(s, "sessions", 20, 12, [("PK", "token_hash", None), ("FK", "user_id", "users")], ancho=250)
    follows = Tabla(s, "follows", 610, 12, [("PK, FK", "follower_id", "users"), ("PK, FK", "followed_id", "users")],
                    ancho=235)
    languages = Tabla(s, "languages", 20, 254, [("PK", "code", None)], ancho=180)
    stories = Tabla(s, "stories", 300, 200, [("PK", "id", None), ("FK", "author_id", "users"),
                                             ("FK", "language", "languages")], ancho=240)
    story_genres = Tabla(s, "story_genres", 610, 200, [("PK, FK", "story_id", "stories"),
                                                       ("PK, FK", "genre_id", "genres")], ancho=235)
    genres = Tabla(s, "genres", 905, 226, [("PK", "id", None)], ancho=85)
    chapters = Tabla(s, "chapters", 20, 380, [("PK", "id", None), ("FK", "story_id", "stories")], ancho=250)
    story_tags = Tabla(s, "story_tags", 610, 380, [("PK, FK", "story_id", "stories"),
                                                   ("PK, FK", "tag_id", "tags")], ancho=235)
    tags = Tabla(s, "tags", 905, 406, [("PK", "id", None)], ancho=85)

    y_users = users.fila(0)
    fk(s, [(users.x, y_users), (sessions.der, sessions.fila(1))], "l", "r")
    fk(s, [(users.der, follows.fila(0)), (follows.x, follows.fila(0))], "r", "l")
    fk(s, [(users.der, follows.fila(1)), (follows.x, follows.fila(1))], "r", "l")
    fk(s, [(420, users.abajo), (420, stories.y)], "b", "t")
    fk(s, [(languages.der, stories.fila(2)), (stories.x, stories.fila(2))], "r", "l")
    fk(s, [(stories.der, story_genres.fila(0)), (story_genres.x, story_genres.fila(0))], "r", "l")
    fk(s, [(genres.x, story_genres.fila(1)), (story_genres.der, story_genres.fila(1))], "l", "r")
    fk(s, [(360, stories.abajo), (360, chapters.fila(1)), (chapters.der, chapters.fila(1))], "b", "r")
    fk(s, [(500, stories.abajo), (500, story_tags.fila(0)), (story_tags.x, story_tags.fila(0))], "b", "l")
    fk(s, [(tags.x, story_tags.fila(1)), (story_tags.der, story_tags.fila(1))], "l", "r")
    s.guardar("mr-1-usuarios-historias.svg")


def mr_comentarios():
    s = SVG(ANCHO_MR, 560, "Modelo relacional: comentarios y notificaciones",
            "Tablas comments y notifications con sus claves foráneas hacia users, stories, chapters y "
            "comments (comments se referencia a sí misma para las respuestas).")
    users = Tabla(s, "users", 430, 50, [("PK", "id", None)], ref=True, ancho=130)
    stories = Tabla(s, "stories", 430, 220, [("PK", "id", None)], ref=True, ancho=130)
    chapters = Tabla(s, "chapters", 430, 390, [("PK", "id", None)], ref=True, ancho=130)
    comments = Tabla(s, "comments", 50, 90, [("PK", "id", None), ("FK", "user_id", "users"),
                                             ("FK", "story_id", "stories"), ("FK", "chapter_id", "chapters"),
                                             ("FK", "parent_id", "comments")], ancho=250)
    notif = Tabla(s, "notifications", 720, 90, [("PK", "id", None), ("FK", "user_id", "users"),
                                                ("FK", "actor_id", "users"), ("FK", "story_id", "stories"),
                                                ("FK", "chapter_id", "chapters"),
                                                ("FK", "comment_id", "comments")], ancho=260)
    # comments (izquierda)
    fk(s, [(users.x, 78), (390, 78), (390, comments.fila(1)), (comments.der, comments.fila(1))], "l", "r", True)
    fk(s, [(stories.x, 260), (360, 260), (360, comments.fila(2)), (comments.der, comments.fila(2))], "l", "r")
    fk(s, [(chapters.x, 430), (330, 430), (330, comments.fila(3)), (comments.der, comments.fila(3))], "l", "r", True)
    fk(s, [(comments.x, comments.fila(0)), (22, comments.fila(0)), (22, comments.fila(4)),
           (comments.x, comments.fila(4))], "l", "l", True)
    # notifications (derecha)
    fk(s, [(users.der, 66), (670, 66), (670, notif.fila(1)), (notif.x, notif.fila(1))], "r", "l")
    fk(s, [(users.der, 92), (640, 92), (640, notif.fila(2)), (notif.x, notif.fila(2))], "r", "l", True)
    fk(s, [(stories.der, 260), (610, 260), (610, notif.fila(3)), (notif.x, notif.fila(3))], "r", "l", True)
    fk(s, [(chapters.der, 430), (585, 430), (585, notif.fila(4)), (notif.x, notif.fila(4))], "r", "l", True)
    fk(s, [(175, comments.abajo), (175, 500), (695, 500), (695, notif.fila(5)), (notif.x, notif.fila(5))],
       "b", "l", True)
    s.texto(ANCHO_MR / 2, 545, NOTA_REF, 13, color=TENUE)
    s.guardar("mr-2-comentarios-notificaciones.svg")


def mr_biblioteca():
    s = SVG(ANCHO_MR, 520, "Modelo relacional: biblioteca, progreso y valoraciones",
            "Tablas reading_lists, reading_list_items, reading_progress y story_ratings con sus claves "
            "foráneas hacia users, stories y chapters.")
    users = Tabla(s, "users", 450, 70, [("PK", "id", None)], ref=True, ancho=130)
    stories = Tabla(s, "stories", 450, 270, [("PK", "id", None)], ref=True, ancho=130)
    chapters = Tabla(s, "chapters", 450, 410, [("PK", "id", None)], ref=True, ancho=130)
    lists = Tabla(s, "reading_lists", 50, 34, [("PK", "id", None), ("FK", "user_id", "users")], ancho=290)
    ratings = Tabla(s, "story_ratings", 50, 170, [("PK, FK", "user_id", "users"),
                                                  ("PK, FK", "story_id", "stories")], ancho=290)
    items = Tabla(s, "reading_list_items", 50, 316, [("PK, FK", "list_id", "reading_lists"),
                                                     ("PK, FK", "story_id", "stories")], ancho=290)
    progress = Tabla(s, "reading_progress", 715, 60, [("PK, FK", "user_id", "users"),
                                                      ("PK, FK", "story_id", "stories"),
                                                      ("FK", "chapter_id", "chapters")], ancho=270)
    fk(s, [(users.x, lists.fila(1)), (lists.der, lists.fila(1))], "l", "r")
    fk(s, [(users.x, 120), (415, 120), (415, ratings.fila(0)), (ratings.der, ratings.fila(0))], "l", "r")
    fk(s, [(stories.x, 290), (390, 290), (390, ratings.fila(1)), (ratings.der, ratings.fila(1))], "l", "r")
    fk(s, [(stories.x, 316), (365, 316), (365, items.fila(1)), (items.der, items.fila(1))], "l", "r")
    fk(s, [(lists.x, lists.fila(0)), (22, lists.fila(0)), (22, items.fila(0)), (items.x, items.fila(0))], "l", "l")
    fk(s, [(users.der, progress.fila(0)), (progress.x, progress.fila(0))], "r", "l")
    fk(s, [(stories.der, 300), (650, 300), (650, progress.fila(1)), (progress.x, progress.fila(1))], "r", "l")
    fk(s, [(chapters.der, 440), (680, 440), (680, progress.fila(2)), (progress.x, progress.fila(2))], "r", "l", True)
    s.texto(ANCHO_MR / 2, 505, NOTA_REF, 13, color=TENUE)
    s.guardar("mr-3-biblioteca-valoraciones.svg")


def mr_moderacion():
    s = SVG(ANCHO_MR, 540, "Modelo relacional: moderación",
            "Tablas reports y moderation_actions con sus claves foráneas hacia users, stories, chapters y "
            "comments. Todas admiten NULL.")
    users = Tabla(s, "users", 440, 56, [("PK", "id", None)], ref=True, ancho=130)
    stories = Tabla(s, "stories", 440, 190, [("PK", "id", None)], ref=True, ancho=130)
    chapters = Tabla(s, "chapters", 440, 310, [("PK", "id", None)], ref=True, ancho=130)
    comments = Tabla(s, "comments", 440, 430, [("PK", "id", None)], ref=True, ancho=130)
    reports = Tabla(s, "reports", 30, 20, [("PK", "id", None), ("FK", "reporter_id", "users"),
                                           ("FK", "reviewed_by", "users"), ("FK", "story_id", "stories"),
                                           ("FK", "chapter_id", "chapters"), ("FK", "comment_id", "comments")],
                    ancho=270)
    acciones = Tabla(s, "moderation_actions", 690, 20, [("PK", "id", None), ("FK", "moderator_id", "users"),
                                                        ("FK", "target_user_id", "users"),
                                                        ("FK", "story_id", "stories")], ancho=290)
    fk(s, [(users.x, reports.fila(1)), (reports.der, reports.fila(1))], "l", "r", True)
    fk(s, [(users.x, reports.fila(2)), (reports.der, reports.fila(2))], "l", "r", True)
    fk(s, [(stories.x, 230), (400, 230), (400, reports.fila(3)), (reports.der, reports.fila(3))], "l", "r", True)
    fk(s, [(chapters.x, 350), (370, 350), (370, reports.fila(4)), (reports.der, reports.fila(4))], "l", "r", True)
    fk(s, [(comments.x, 470), (340, 470), (340, reports.fila(5)), (reports.der, reports.fila(5))], "l", "r", True)
    fk(s, [(users.der, acciones.fila(1)), (acciones.x, acciones.fila(1))], "r", "l", True)
    fk(s, [(users.der, acciones.fila(2)), (acciones.x, acciones.fila(2))], "r", "l", True)
    fk(s, [(stories.der, 230), (640, 230), (640, acciones.fila(3)), (acciones.x, acciones.fila(3))], "r", "l", True)
    s.texto(ANCHO_MR / 2, 525, NOTA_REF.replace("en la figura de usuarios e historias", "en otras figuras"), 13,
            color=TENUE)
    s.guardar("mr-4-moderacion.svg")


def mr_leyenda():
    # Estrecha a propósito: va en una página vertical (624 px), junto a la introducción.
    s = SVG(640, 170, "Notación del modelo relacional", "Leyenda de la notación pata de gallo.")
    Tabla(s, "tabla", 20, 20, [("PK", "id", None)], ancho=110)
    s.texto(150, 38, "PK: clave primaria (en coral).", 14, anclaje="start")
    s.texto(150, 58, "FK: clave foránea (en malva), seguida de la tabla a la que apunta.", 14, anclaje="start")
    s.texto(150, 78, "PK, FK: forma parte de una clave primaria compuesta y además es foránea.", 14,
            anclaje="start")
    fk(s, [(20, 118), (130, 118)], "r", "l")
    s.texto(150, 123, "Exactamente uno → cero o muchos: la clave foránea es obligatoria (NOT NULL).", 14,
            anclaje="start")
    fk(s, [(20, 150), (130, 150)], "r", "l", True)
    s.texto(150, 155, "Cero o uno → cero o muchos: la clave foránea admite NULL.", 14, anclaje="start")
    s.guardar("mr-0-leyenda.svg")


# ---------------------------------------------------------------- arquitectura

def caja(svg, x, y, w, h, lineas, tam=15, relleno=NODO, primera_negrita=True):
    svg.add("formas", f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="7" fill="{relleno}" '
                      f'stroke="{NODO_BORDE}" stroke-width="1.4"/>')
    alto_linea = tam * 1.25
    y0 = y + h / 2 - (len(lineas) - 1) * alto_linea / 2 + tam * 0.35
    for i, l in enumerate(lineas):
        svg.texto(x + w / 2, y0 + i * alto_linea, l, tam if i == 0 else tam - 1.5,
                  "700" if (i == 0 and primera_negrita) else None, color=TEXTO if i == 0 else TENUE)


def flecha(svg, puntos, rotulo=None, en=None, punteada=False, marca="llena"):
    d = "M" + " L".join(f"{x:.1f} {y:.1f}" for x, y in puntos)
    extra = ' stroke-dasharray="6 4"' if punteada else ""
    fin = f' marker-end="url(#{marca})"' if marca else ""
    svg.add("lineas", f'<path d="{d}" fill="none" stroke="{LINEA}" stroke-width="1.5"{extra}{fin}/>')
    if rotulo:
        svg.etiqueta(en[0], en[1], rotulo)


def cilindro(svg, x, y, w, h, titulo, sub):
    svg.add("formas", f'<path d="M{x} {y} v{h} a{w / 2} 13 0 0 0 {w} 0 v{-h}" fill="{NODO}" '
                      f'stroke="{NODO_BORDE}" stroke-width="1.4"/>')
    svg.add("formas", f'<ellipse cx="{x + w / 2}" cy="{y}" rx="{w / 2}" ry="13" fill="{NODO}" '
                      f'stroke="{NODO_BORDE}" stroke-width="1.4"/>')
    svg.texto(x + w / 2, y + h / 2 + 8, titulo, 15, "700")
    svg.texto(x + w / 2, y + h / 2 + 27, sub, 13.5, color=TENUE)


def grupo(svg, x, y, w, h, titulo, titulo_x=None, anclaje="middle"):
    svg.add("fondo", f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="9" fill="#ffffff" '
                      f'stroke="{SIS_BORDE}" stroke-width="1.5"/>')
    if titulo:
        svg.texto(titulo_x if titulo_x is not None else x + w / 2, y + 25, titulo, 16, "700", anclaje=anclaje,
                  capa="fondo")


def arq_general():
    """Vista general: frontend y backend, con el servidor Go partido por la línea que los separa."""
    W, H = 1000, 590
    s = SVG(W, H, "Arquitectura de YorTale: frontend y backend",
            "El navegador y la parte de presentación del servidor Go (plantillas templ y archivos "
            "estáticos) forman el frontend; la parte de lógica del servidor Go (router, middleware y "
            "features) y los servicios externos (PostgreSQL en Neon y Cloudinary) forman el backend. El "
            "servidor Go es un solo binario, atravesado por la línea que separa ambos lados.")
    corte = 470
    s.add("fondo", f'<path d="M{corte} 8 H22 Q8 8 8 22 V568 Q8 582 22 582 H{corte} Z" fill="#8b5cf6" fill-opacity="0.10"/>')
    s.add("fondo", f'<path d="M{corte} 8 H978 Q992 8 992 22 V568 Q992 582 978 582 H{corte} Z" fill="#f97316" fill-opacity="0.10"/>')
    s.texto(24, 34, "Frontend", 20, "700", anclaje="start", color="#6d28d9", capa="fondo")
    s.texto(976, 34, "Backend", 20, "700", anclaje="end", color="#c2410c", capa="fondo")

    grupo(s, 24, 62, 190, 450, "Navegador")
    grupo(s, 272, 62, 418, 450, None)
    grupo(s, 742, 62, 234, 450, "Servicios externos")
    s.add("fondo", f'<line x1="{corte}" y1="8" x2="{corte}" y2="582" stroke="{TEXTO}" stroke-opacity="0.55" '
                    f'stroke-width="2" stroke-dasharray="9 6"/>')
    s.etiqueta(corte, 92, "Servidor Go (un solo binario)", tam=16, color=TEXTO, fondo="#ffffff")
    s.capas["etiquetas"][-1] = s.capas["etiquetas"][-1].replace('font-size="16"', 'font-size="16" font-weight="700"')
    s.texto(371, 124, "presentación", 14, color="#6d28d9", estilo="italic")
    s.texto(580, 124, "lógica", 14, color="#c2410c", estilo="italic")

    caja(s, 42, 110, 154, 66, ["htmx 4", "formularios y", "fragmentos"], tam=15)
    caja(s, 42, 226, 154, 56, ["Alpine.js 3", "componentes pequeños"], tam=15)
    caja(s, 42, 340, 154, 96, ["HTML", "renderizado en", "el servidor"], tam=15)
    caja(s, 292, 350, 158, 60, ["/static/", "CSS y JS (go:embed)"], tam=15)
    caja(s, 292, 440, 158, 52, ["Plantillas templ"], tam=15)
    caja(s, 500, 150, 170, 60, ["Router", "ServeMux + middleware"], tam=15)
    caja(s, 500, 262, 170, 84, ["Features", "handler → service", "→ repository"], tam=15)
    cilindro(s, 774, 112, 170, 86, "PostgreSQL", "en Neon (pgx/v5)")
    caja(s, 774, 262, 170, 60, ["Cloudinary", "Upload API (REST)"], tam=15)
    caja(s, 764, 380, 190, 106, ["Cloudinary CDN", "portadas: cover_sm/lg", "avatares: avatar_sm/md/lg", "f_auto"],
         tam=15)

    flecha(s, [(196, 143), (498, 170)], "hx-post / hx-get", (365, 152))
    flecha(s, [(196, 352), (232, 352), (232, 198), (498, 198)], "GET / POST", (370, 198))
    flecha(s, [(196, 380), (290, 380)], "css, js", (244, 372))
    flecha(s, [(585, 210), (585, 260)])
    flecha(s, [(530, 346), (530, 466), (452, 466)], "renderiza", (530, 410))
    flecha(s, [(292, 480), (240, 480), (240, 420), (198, 420)], "página o\nfragmento", (240, 440))
    flecha(s, [(670, 285), (712, 285), (712, 155), (772, 155)], "SQL", (712, 225))
    flecha(s, [(670, 318), (772, 300)], "subir y\nborrar", (722, 330))
    flecha(s, [(859, 322), (859, 378)], None, punteada=True, marca=None)
    s.etiqueta(859, 355, "originales")
    flecha(s, [(119, 436), (119, 548), (859, 548), (859, 488)], "portadas y fotos de perfil", (620, 552))
    s.guardar("arq-1-general.svg")


def arq_capas():
    W, H = 780, 720
    s = SVG(W, H, "Arquitectura en capas de YorTale",
            "Cinco capas: presentación (navegador y plantillas), HTTP (router, middleware y handlers), "
            "negocio (servicios e interfaces), acceso a datos (repositorios y cliente de Cloudinary) y "
            "datos (PostgreSQL en Neon y Cloudinary).")
    bandas = [("Presentación", 12, 124, "#f3eefc"), ("HTTP", 146, 124, "#fdf1e7"), ("Negocio", 280, 124, "#fdf1e7"),
              ("Acceso a\ndatos", 414, 110, "#fdf1e7"), ("Datos", 534, 176, "#eef3ee")]
    for nombre, y, h, color in bandas:
        s.add("fondo", f'<rect x="12" y="{y}" width="{W - 24}" height="{h}" rx="10" fill="{color}" stroke="#d9cfc6"/>')
        for i, l in enumerate(nombre.split("\n")):
            s.texto(26, y + 28 + i * 19, l, 16, "700", anclaje="start", capa="fondo", color=TENUE)
    A, B, w = 150, 480, 280
    caja(s, A, 36, w, 76, ["Navegador", "HTML del servidor, htmx 4,", "Alpine.js 3"])
    caja(s, B, 36, w, 76, ["Plantillas templ y /static/", "páginas, fragmentos,", "CSS y JS embebidos"])
    caja(s, A, 170, w, 76, ["Router y middleware", "ServeMux, Logger, CrossOrigin-", "Protection, LoadUser, Sidebar"])
    caja(s, B, 170, w, 76, ["Handlers (handler.go)", "leen el formulario y eligen", "página o fragmento"])
    caja(s, B, 304, w, 76, ["Servicios (service.go)", "reglas de negocio, validación", "y permisos"])
    caja(s, A, 304, w, 76, ["Interfaces pequeñas", "userStore, sessionStore,", "CoverStore…"])
    caja(s, B, 432, w, 70, ["Repositorios", "*_repository.go: único", "sitio con SQL (pgx/v5)"])
    caja(s, A, 432, w, 70, ["Cliente de Cloudinary", "llamadas REST, sin SDK"])
    cilindro(s, B + 40, 572, w - 80, 86, "PostgreSQL", "Neon; tsvector y pg_trgm")
    caja(s, A, 566, w, 76, ["Cloudinary", "Upload API y CDN", "de imágenes"])

    flecha(s, [(B, 74), (A + w + 2, 74)], "HTML", (B - 50, 66))
    flecha(s, [(A + 140, 112), (A + 140, 168)], "petición", (A + 185, 146))
    flecha(s, [(A + w, 208), (B - 2, 208)], "ruta", (B - 50, 200))
    flecha(s, [(B + 140, 170), (B + 140, 114)], "renderiza", (B + 195, 146))
    flecha(s, [(B + 140, 246), (B + 140, 302)], "llama", (B + 175, 280))
    flecha(s, [(B, 342), (A + w + 2, 342)], "usa", (B - 50, 334))
    hueca = f'fill="none" stroke="{LINEA}" stroke-width="1.5" stroke-dasharray="6 4" marker-end="url(#hueca)"'
    s.add("lineas", f'<path d="M{A + 140} 432 L{A + 140} 382" {hueca}/>')
    s.add("lineas", f'<path d="M{B} 467 L{B - 25} 467 L{B - 25} 398 L{A + w - 30} 398 L{A + w - 30} 382" {hueca}/>')
    s.etiqueta(B - 25, 425, "implementan")
    flecha(s, [(B + 140, 502), (B + 140, 557)], "SQL", (B + 165, 532))
    flecha(s, [(A + 140, 502), (A + 140, 564)], "sube y borra", (A + 190, 536))
    flecha(s, [(A + 20, 112), (A + 20, 130), (132, 130), (132, 690), (A + 60, 690), (A + 60, 644)],
           None, punteada=True)
    s.etiqueta(132, 470, "imágenes\n(CDN)")
    s.guardar("arq-2-capas.svg")


if __name__ == "__main__":
    arq_general()
    arq_capas()
    cu_actores()
    cu_explorar()
    cu_leer()
    cu_cuenta()
    cu_lector()
    cu_escritura()
    cu_moderacion()
    mr_leyenda()
    mr_nucleo()
    mr_comentarios()
    mr_biblioteca()
    mr_moderacion()
