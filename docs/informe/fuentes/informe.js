// Genera docs/informe/informe-yortale.docx (formato APA 7, carta).
//
// Uso:
//   python3 docs/informe/fuentes/diagramas.py          # SVG de los diagramas
//   (pasar cada SVG a PNG a 192 ppp en $PNG_DIR, p. ej. con inkscape: es el respaldo para Word)
//   NODE_PATH=<carpeta con node_modules/docx, versión 9.16 o posterior> PNG_DIR=<pngs> node docs/informe/fuentes/informe.js
"use strict";
const fs = require("fs");
const path = require("path");
const {
  Document, Packer, Paragraph, TextRun, ImageRun, Table, TableRow, TableCell, WidthType, ShadingType,
  AlignmentType, HeadingLevel, PageOrientation, Header, PageNumber, TableOfContents, ExternalHyperlink,
  BorderStyle, LevelFormat, VerticalAlign, PageBreak,
} = require("docx");
const { estimatePageNumbers } = require("docx/layout");

const RAIZ = path.resolve(__dirname, "..");
const DIAGRAMAS = path.join(RAIZ, "diagramas");
const CAPTURAS = path.join(RAIZ, "capturas");
const PNG_DIR = process.env.PNG_DIR;
const SALIDA = path.join(RAIZ, "informe-yortale.docx");

const FUENTE = "Calibri";
const MONO = "Consolas";
const ANCHO_V = 9360;   // ancho útil en DXA de una página vertical (6,5 in)
const ANCHO_H = 12960;  // ancho útil de una página horizontal (9 in)

// ---------------------------------------------------------------- texto

// Convierte un texto con **negrita**, *cursiva*, `código` y [[pendiente]] en TextRun.
function runs(texto, base = {}) {
  if (Array.isArray(texto)) return texto.flatMap((t) => (typeof t === "string" ? runs(t, base) : [t]));
  const partes = [];
  const re = /(\*\*[^*]+\*\*|\*[^*]+\*|`[^`]+`|\[\[[^\]]+\]\])/g;
  let ultimo = 0;
  let m;
  while ((m = re.exec(texto))) {
    if (m.index > ultimo) partes.push(new TextRun({ ...base, text: texto.slice(ultimo, m.index) }));
    const s = m[0];
    if (s.startsWith("**")) partes.push(new TextRun({ ...base, text: s.slice(2, -2), bold: true }));
    else if (s.startsWith("`")) partes.push(new TextRun({ ...base, text: s.slice(1, -1), font: MONO, size: (base.size || 22) - 2 }));
    else if (s.startsWith("[[")) partes.push(new TextRun({ ...base, text: "[" + s.slice(2, -2) + "]", highlight: "yellow" }));
    else partes.push(new TextRun({ ...base, text: s.slice(1, -1), italics: true }));
    ultimo = m.index + s.length;
  }
  if (ultimo < texto.length) partes.push(new TextRun({ ...base, text: texto.slice(ultimo) }));
  return partes;
}

const P = (texto) => new Paragraph({ indent: { firstLine: 720 }, children: runs(texto) });
const PSin = (texto, opts = {}) => new Paragraph({ ...opts, children: runs(texto) });
const H1 = (t) => new Paragraph({ heading: HeadingLevel.HEADING_1, children: [new TextRun(t)] });
const H2 = (t) => new Paragraph({ heading: HeadingLevel.HEADING_2, children: [new TextRun(t)] });
const H3 = (t) => new Paragraph({ heading: HeadingLevel.HEADING_3, children: [new TextRun(t)] });
const vinetas = (items) => items.map((t) => new Paragraph({ numbering: { reference: "vinetas", level: 0 }, children: runs(t) }));
let listasNumeradas = 0;
const numerada = (items) => {
  const ref = "numeros-" + ++listasNumeradas;
  return items.map((t) => new Paragraph({ numbering: { reference: ref, level: 0 }, children: runs(t) }));
};
const enlace = (texto, url) => new ExternalHyperlink({ link: url, children: [new TextRun({ text: texto, style: "Hyperlink" })] });
const saltoDePagina = () => new Paragraph({ children: [new PageBreak()] });

// ---------------------------------------------------------------- tablas y figuras

let nTabla = 0;
let nFigura = 0;
const etiqueta = (tipo, n, titulo) => [
  new Paragraph({ keepNext: true, spacing: { before: 240 }, children: [new TextRun({ text: `${tipo} ${n}`, bold: true })] }),
  new Paragraph({ keepNext: true, children: [new TextRun({ text: titulo, italics: true })] }),
];

const borde = { style: BorderStyle.SINGLE, size: 4, color: "BFB2A6" };
const bordes = { top: borde, bottom: borde, left: borde, right: borde };

function celda(contenido, ancho, { cabecera = false, sombra } = {}) {
  const parrafos = (Array.isArray(contenido) && contenido.every((c) => c instanceof Paragraph))
    ? contenido
    : String(contenido).split("\n").map((linea) => new Paragraph({
      spacing: { line: 240, before: 40, after: 40 },
      children: runs(linea, { size: 20, bold: cabecera || undefined }),
    }));
  return new TableCell({
    borders: bordes,
    width: { size: ancho, type: WidthType.DXA },
    shading: (cabecera || sombra) ? { fill: cabecera ? "F3E7DD" : sombra, type: ShadingType.CLEAR, color: "auto" } : undefined,
    margins: { top: 60, bottom: 60, left: 100, right: 100 },
    verticalAlign: VerticalAlign.TOP,
    children: parrafos,
  });
}

// columnas: [[cabecera, ancho en DXA], ...]; filas: arrays de textos.
function tabla(titulo, columnas, filas, { nota, sombraPrimera = false } = {}) {
  const anchos = columnas.map((c) => c[1]);
  const total = anchos.reduce((a, b) => a + b, 0);
  const t = new Table({
    width: { size: total, type: WidthType.DXA },
    columnWidths: anchos,
    rows: [
      new TableRow({ tableHeader: true, cantSplit: true, children: columnas.map(([h, w]) => celda(h, w, { cabecera: true })) }),
      ...filas.map((fila) => new TableRow({
        cantSplit: true,
        children: fila.map((c, i) => celda(c, anchos[i], { sombra: sombraPrimera && i === 0 ? "FAF6F2" : undefined })),
      })),
    ],
  });
  const salida = [...etiqueta("Tabla", ++nTabla, titulo), t];
  if (nota) salida.push(new Paragraph({ spacing: { before: 120 }, children: [new TextRun({ text: "Nota. ", italics: true }), ...runs(nota)] }));
  else salida.push(new Paragraph({ spacing: { line: 240 }, children: [] }));
  return salida;
}

function tamPng(archivo) {
  const b = fs.readFileSync(archivo);
  return { w: b.readUInt32BE(16), h: b.readUInt32BE(20) };
}

function tamSvg(archivo) {
  const s = fs.readFileSync(archivo, "utf8");
  const m = s.match(/<svg[^>]*\swidth="([\d.]+)"[^>]*\sheight="([\d.]+)"/);
  return { w: +m[1], h: +m[2] };
}

// Imagen ajustada a un máximo en píxeles (96 ppp: 624 px = 6,5 in).
function imagen(nombre, maxW, maxH) {
  let run;
  let w;
  let h;
  if (nombre.endsWith(".svg")) {
    const svg = path.join(DIAGRAMAS, nombre);
    ({ w, h } = tamSvg(svg));
    const k = Math.min(maxW / w, maxH / h, 1.5);
    const png = path.join(PNG_DIR, nombre.replace(/\.svg$/, ".png"));
    run = new ImageRun({
      type: "svg", data: fs.readFileSync(svg), transformation: { width: Math.round(w * k), height: Math.round(h * k) },
      fallback: { type: "png", data: fs.readFileSync(png) },
      altText: { title: nombre, description: nombre, name: nombre },
    });
  } else {
    const png = path.join(CAPTURAS, nombre);
    ({ w, h } = tamPng(png));
    const k = Math.min(maxW / w, maxH / h, 1);
    run = new ImageRun({
      type: "png", data: fs.readFileSync(png), transformation: { width: Math.round(w * k), height: Math.round(h * k) },
      altText: { title: nombre, description: nombre, name: nombre },
    });
  }
  return run;
}

function figura(titulo, imagenes, { nota, maxW = 624, maxH = 700 } = {}) {
  const lista = Array.isArray(imagenes) ? imagenes : [imagenes];
  const salida = [...etiqueta("Figura", ++nFigura, titulo)];
  salida.push(new Paragraph({
    alignment: AlignmentType.CENTER, keepNext: !!nota, spacing: { line: 240, before: 120, after: 120 },
    children: lista.flatMap((n, i) => {
      const r = [imagen(n, lista.length > 1 ? (maxW - 20 * (lista.length - 1)) / lista.length : maxW, maxH)];
      if (i < lista.length - 1) r.push(new TextRun("   "));
      return r;
    }),
  }));
  if (nota) salida.push(new Paragraph({ children: [new TextRun({ text: "Nota. ", italics: true }), ...runs(nota)] }));
  return salida;
}

const pendiente = (texto) => new Paragraph({
  alignment: AlignmentType.CENTER, spacing: { before: 120, after: 120 },
  border: { top: borde, bottom: borde, left: borde, right: borde },
  children: [new TextRun({ text: texto, highlight: "yellow", italics: true })],
});

// ---------------------------------------------------------------- contenido

const integrantes = "Manuel Alejandro Borrero, Daniel Alejandro Luna, Juan Diego Valencia y Keider Julian Chavarria";
const titulo = "YorTale: plataforma web de lectura y publicación de historias";
const URL_REPO = "https://github.com/diegovhdev/yortale";
const URL_TRELLO = "https://trello.com/b/lUjk9Odq/yortale-desarrollo";
const URL_FIGMA = "https://www.figma.com/design/M4sNYXcax7OYm7pAR8Ebew/YorTale?node-id=4-13";

const centro = (hijos, extra = {}) => new Paragraph({ alignment: AlignmentType.CENTER, ...extra, children: hijos });

const portada = [
  ...Array.from({ length: 4 }, () => new Paragraph({ children: [] })),
  centro([new TextRun({ text: titulo, bold: true })]),
  new Paragraph({ children: [] }),
  centro(runs(integrantes)),
  centro(runs("Tecnología en Desarrollo de Software, Universidad del Valle, Seccional Eje Cafetero")),
  centro(runs("Desarrollo de Software 2")),
  centro(runs("Profesor: Cristhian Johan Rodriguez Cardona")),
  centro(runs("7 de diciembre de 2026")),
];

const indice = [
  new Paragraph({ alignment: AlignmentType.CENTER, children: [new TextRun({ text: "Tabla de contenido", bold: true })] }),
  new TableOfContents("Tabla de contenido", { hyperlink: true, headingStyleRange: "1-2" }),
];

const introduccion = [
  centro([new TextRun({ text: titulo, bold: true })]),
  P("YorTale es una plataforma web para leer y publicar historias escritas por su propia comunidad: novelas por capítulos, relatos cortos y fanfics. Está pensada para lectores que buscan contenido nuevo y para escritores aficionados que quieren un lugar donde publicar su obra por entregas, darla a conocer y recibir comentarios. Este documento presenta los objetivos del proyecto, el problema que aborda y su justificación, la arquitectura del sistema, los requerimientos y casos de uso, el prototipo de la interfaz, el modelo relacional de la base de datos y las evidencias del desarrollo."),
  P("El sistema está en funcionamiento: ya permite registrarse, publicar historias con capítulos, explorarlas con búsqueda y filtros, leerlas, comentarlas, guardarlas en una biblioteca personal con el progreso de lectura y moderar el contenido reportado. El código fuente es público en GitHub y el trabajo se organizó en un tablero de Trello."),
];

const objetivos = [
  H1("Objetivos"),
  H2("Objetivo general"),
  P("Desarrollar una plataforma web de lectura y publicación de historias por capítulos que permita a lectores y escritores aficionados encontrar, leer, organizar, comentar y publicar contenido literario, con herramientas de clasificación, búsqueda y moderación que hagan el contenido fácil de encontrar y seguro de consultar."),
  H2("Objetivos específicos"),
  ...numerada([
    "Identificar las necesidades de lectores y escritores aficionados y expresarlas como historias de usuario, requerimientos funcionales y no funcionales y casos de uso.",
    "Diseñar la arquitectura del sistema y un modelo relacional en PostgreSQL que soporte historias por capítulos, su clasificación (géneros, etiquetas, advertencias de contenido e idiomas) y la interacción entre usuarios.",
    "Prototipar la interfaz en Figma y llevarla a un diseño final que funcione en computador y en móvil, incluso sin JavaScript.",
    "Implementar la publicación y la lectura de historias, la búsqueda con filtros, la biblioteca personal con progreso de lectura, los comentarios y la moderación de contenido.",
    "Organizar el desarrollo con un tablero ágil en Trello y control de versiones en GitHub, y comprobar el funcionamiento con pruebas automatizadas.",
  ]),
];

const problema = [
  H1("Problema"),
  P("La ficción publicada por entregas reúne en internet a una comunidad amplia de lectores y escritores aficionados, repartida entre plataformas como Wattpad, Archive of Our Own o Royal Road (Wattpad, s.f.; Organization for Transformative Works, s.f.; Royal Road, s.f.). Cada una clasifica las historias, advierte sobre el contenido sensible y organiza la lectura a su manera, y no todas ofrecen las mismas herramientas a quien lee y a quien escribe."),
  P("Para el lector hay tres dificultades concretas. La primera es encontrar historias que coincidan con sus gustos entre muchas publicaciones cuando la clasificación por géneros y etiquetas es pobre o no se puede combinar en una búsqueda. La segunda es evitar el contenido que no quiere ver, como la violencia gráfica o la muerte de un personaje principal, cuando las advertencias no existen o no sirven como filtro. La tercera es llevar la cuenta de por dónde va en cada historia y de qué capítulos se han publicado desde la última vez, porque las historias crecen por entregas durante semanas o meses."),
  P("Para el escritor aficionado, publicar exige organizar la obra en capítulos, guardar borradores sin hacerlos públicos, corregir lo que ya publicó y conocer la respuesta de sus lectores. A esto se suma la necesidad de un espacio moderado, en el que el contenido que incumple las normas pueda reportarse y retirarse sin depender de que el propio autor lo haga."),
  P("De ahí surge la pregunta que orienta el proyecto: **¿cómo construir una plataforma web que centralice la lectura y la publicación de historias por capítulos, facilite encontrar contenido por género, etiquetas y advertencias, permita a cada lector seguir su progreso y ofrezca herramientas de moderación?**"),
];

const justificacion = [
  H1("Justificación"),
  P("YorTale busca fomentar la lectura y la escritura creando un espacio en el que ambas actividades se alimentan: quien lee descubre autores nuevos y les responde con comentarios y favoritos, y quien escribe encuentra lectores y una forma ordenada de publicar. El brief del proyecto lo plantea como una plataforma participativa, donde el usuario puede consumir contenido y, al mismo tiempo, crearlo."),
  P("Para el lector, la plataforma reúne en una sola búsqueda el texto (título, sinopsis y etiquetas), los géneros, el tipo de obra, las etiquetas que quiere incluir o excluir, las advertencias de contenido y las fechas de publicación. Las advertencias siguen el modelo de Archive of Our Own (Organization for Transformative Works, s.f.): el autor debe elegir al menos una, incluida la opción de no advertir, y el lector puede ocultar las historias que las tengan. La biblioteca personal calcula los capítulos sin leer y los nuevos de cada historia seguida, de modo que el lector sabe qué le queda por leer sin revisar cada historia."),
  P("Para el escritor, cada historia empieza como borrador y solo se publica cuando tiene un capítulo publicado. Los capítulos publicados van siempre antes que los borradores, como en Royal Road (Royal Road, s.f.), de forma que el orden de publicación es también el orden de lectura. Los comentarios por capítulo, con respuestas, dan al autor una respuesta directa de sus lectores, y las notificaciones le avisan de esos comentarios y de sus seguidores nuevos; a los lectores les avisan de las respuestas a sus comentarios y de las historias nuevas de los autores que siguen."),
  P("Desde el punto de vista técnico, el sistema renderiza el HTML en el servidor y usa htmx solo para mejorar la experiencia (htmx, s.f.): cada página y cada formulario funcionan sin JavaScript, lo que hace la plataforma ligera en conexiones lentas y en teléfonos modestos. La seguridad sigue prácticas reconocidas, como guardar las contraseñas con Argon2id (OWASP Foundation, s.f.) y protegerse de las peticiones entre sitios. Por último, el proyecto permite aplicar de forma integrada lo aprendido en ingeniería de software: levantamiento de requerimientos, casos de uso, diseño de la arquitectura y de la base de datos, prototipado, control de versiones y gestión ágil."),
];

const arquitectura = [
  H1("Arquitectura del sistema"),
  P("YorTale es un **monolito** escrito en Go: un único programa contiene el servidor web, la lógica de negocio y el acceso a datos, y lleva dentro los archivos estáticos (CSS y JavaScript). El servidor genera el HTML de cada página con plantillas templ (templ, s.f.) y lo envía ya listo al navegador; htmx 4 intercambia solo el fragmento de la página que cambia, y Alpine.js 3 añade interactividad pequeña y local (Alpine.js, s.f.). No hay una API JSON ni una aplicación de página única. Los datos viven en PostgreSQL, alojado en Neon (Neon, s.f.), y las portadas y fotos de perfil, en Cloudinary (Cloudinary, s.f.)."),
  H2("Vista general"),
  P("La Figura 1 separa el sistema en dos lados. El **frontend** es lo que llega al navegador y se ejecuta allí: el HTML, htmx, Alpine.js y, del lado del servidor, las plantillas y los archivos estáticos que solo producen lo que el navegador recibe. El **backend** reúne la lógica y los datos: el router con su middleware, las funcionalidades (cada una con su handler, su servicio y su repositorio) y los servicios externos. El servidor Go aparece atravesado por la línea que separa ambos lados porque es un solo binario que cumple los dos papeles."),
];

// La Figura 1 va sola en una página horizontal; el resto de la arquitectura, en vertical.
const figuraGeneral = figura("Arquitectura general: frontend y backend", "arq-1-general.svg", {
  maxW: 864, maxH: 480,
  nota: "La línea punteada separa lo que se usa en el navegador (frontend) de la lógica y los datos (backend). Elaboración propia.",
});

const arquitectura2 = [
  P("Las páginas enlazan directamente a la CDN de Cloudinary, que entrega cada imagen en un tamaño fijo (portadas de 200×300 y 600×900 píxeles, avatares de 64, 96 y 256 píxeles) y en el formato que acepte el navegador; las imágenes no pasan por el servidor. Si no se configura Cloudinary, la aplicación sigue funcionando con portadas y avatares generados a partir del título o del nombre."),
  H2("Arquitectura en capas"),
  P("Dentro del servidor, cada petición atraviesa las capas de la Figura 2. La capa HTTP recibe la petición, la pasa por el middleware y el router y la entrega al handler de la funcionalidad, que lee el formulario y decide si responde con una página completa o solo con un fragmento. La capa de negocio (los servicios) aplica las reglas y los permisos y depende de interfaces pequeñas, no de los repositorios concretos, de modo que se puede probar con implementaciones en memoria. La capa de acceso a datos es la única que ejecuta SQL."),
  ...figura("Arquitectura en capas", "arq-2-capas.svg", {
    nota: "Las flechas punteadas con punta hueca indican que los repositorios y el cliente de Cloudinary implementan las interfaces de las que dependen los servicios. Elaboración propia.",
    maxH: 640,
  }),
  H2("Organización del código"),
  P("El código se organiza por funcionalidades (features): cada paquete de `internal/` reúne el handler, el servicio, el repositorio y las plantillas de una parte del sistema (Tabla 1). Las dependencias van en un solo sentido: `auth` no importa ninguna otra funcionalidad, y `platform` no importa ninguna. Cuando `stories` necesita dibujar algo que pertenece a otra funcionalidad, como los comentarios o el botón de la biblioteca bajo cada capítulo, o el bloque de seguidores del perfil de un autor, declara una interfaz pequeña y `main.go` le entrega la implementación (inversión de dependencias)."),
  ...tabla("Paquetes del sistema y su responsabilidad", [["Paquete", 2200], ["Responsabilidad", 7160]], [
    ["`auth`", "Cuentas, inicio y cierre de sesión, sesiones, ajustes del perfil y de la cuenta, foto de perfil."],
    ["`stories`", "Historias y capítulos, exploración y búsqueda, etiquetas, perfiles públicos de autor, y la gestión de géneros e idiomas por parte de los administradores."],
    ["`comments`", "Comentarios en los capítulos, con un nivel de respuestas."],
    ["`library`", "Biblioteca del lector: historias seguidas, favoritas, historial y progreso de lectura."],
    ["`follows`", "Seguir a autores desde su perfil y contar sus seguidores."],
    ["`notifications`", "Notificaciones de respuestas, comentarios, seguidores e historias nuevas, que crean las demás funcionalidades; su página y el número sin leer de la cabecera."],
    ["`moderation`", "Reportes de historias, capítulos y comentarios, cola de moderación, ocultar historias, borrar comentarios, suspender cuentas, roles y registro de acciones."],
    ["`home`", "Página de inicio y columna lateral (historia en curso y novedades)."],
    ["`legal`", "Términos de uso y política de privacidad."],
    ["`platform`", "Código compartido sin lógica de negocio: configuración, base de datos, middleware, utilidades HTTP, cliente de Cloudinary y lectura de imágenes."],
    ["`server`", "Registro de todas las rutas (`routes.go`): el único lugar que conoce todas las funcionalidades."],
    ["`web`", "Componentes de plantilla compartidos (layout, campos, avatar, paginación) y archivos estáticos."],
  ], { sombraPrimera: true }),
  H2("Tecnologías"),
  ...tabla("Tecnologías utilizadas", [["Tecnología", 2300], ["Uso en YorTale", 3900], ["Motivo de la elección", 3160]], [
    ["Go 1.26 (`net/http`)", "Servidor web, router y lógica de negocio, sin framework.", "La biblioteca estándar cubre el enrutamiento y la protección contra peticiones entre sitios (The Go Authors, s.f.); un binario único es fácil de desplegar."],
    ["templ", "Plantillas HTML tipadas, compiladas a Go.", "Detecta errores de las plantillas al compilar."],
    ["htmx 4", "Envía formularios y reemplaza solo el fragmento que cambia.", "Mejora la experiencia sin escribir una aplicación de página única."],
    ["Alpine.js 3", "Selector de géneros y etiquetas, vista previa de imágenes, reordenar capítulos.", "Interactividad local con muy poco código."],
    ["PostgreSQL (Neon) y pgx v5", "Única fuente de datos; búsqueda de texto completo y por similitud.", "`tsvector` y `pg_trgm` evitan un motor de búsqueda aparte (PostgreSQL Global Development Group, s.f.)."],
    ["Cloudinary", "Almacenamiento y entrega de portadas y fotos de perfil.", "Redimensiona y convierte las imágenes en su CDN."],
    ["Argon2id", "Derivación de las contraseñas guardadas.", "Algoritmo recomendado para almacenar contraseñas (OWASP Foundation, s.f.)."],
  ]),
  H2("Recorrido de una petición"),
  P("Cada petición sigue el mismo camino, que se configura en un único archivo de rutas:"),
  ...numerada([
    "`middleware.Logger` registra el método, la ruta, el estado y la duración.",
    "Los archivos de `/static/` se sirven directamente, fuera de la cadena de sesión.",
    "`http.CrossOriginProtection` rechaza las peticiones que cambian datos cuando vienen de otro sitio.",
    "`auth.LoadUser` lee la cookie de sesión y pone el usuario actual en el contexto de la petición.",
    "`home.Sidebar` deja preparada la carga de la columna lateral, que solo se ejecuta si la página la muestra.",
    "El router elige la ruta; las rutas protegidas exigen sesión (`RequireUser`) o un rol (`RequireRole`).",
    "El handler llama al servicio, este al repositorio, y la respuesta es una página o un fragmento renderizado o, tras un formulario correcto, una redirección (303, o `HX-Redirect` con htmx).",
  ]),
  H2("Seguridad"),
  ...vinetas([
    "Las contraseñas se guardan con Argon2id; los parámetros viajan dentro de cada hash, así que se pueden endurecer sin invalidar los anteriores.",
    "Las sesiones se guardan en el servidor: la cookie lleva un token aleatorio y la base de datos solo guarda su hash SHA-256. Duran 30 días y, al cambiar la contraseña, se cierran las de los demás dispositivos.",
    "Contra las peticiones falsificadas entre sitios se usa la comprobación de `Sec-Fetch-Site` y `Origin` de Go, junto con cookies `SameSite=Lax`; ninguna ruta que cambia datos usa `GET`.",
    "El inicio de sesión responde igual a un usuario inexistente que a una contraseña equivocada, y a quien no puede ver una historia se le responde 404 para no revelar que existe.",
  ]),
];

// Historias de usuario del tablero de Trello (estado del 7 de diciembre de 2026).
const hu = [
  ["HU1", "Como visitante, quiero registrar un usuario para poder interactuar con las historias.", "Hecha"],
  ["HU2", "Como usuario, quiero iniciar sesión para poder interactuar con las historias.", "Hecha"],
  ["HU3", "Como usuario, quiero que haya un sistema de géneros para poder buscar más fácil el tipo de historias que más me gusta.", "Hecha"],
  ["HU4", "Como usuario, quiero que haya un sistema de advertencias de contenido para poder evitar historias cuyo contenido me pueda disgustar.", "Hecha"],
  ["HU5", "Como usuario escritor, quiero crear mis historias para compartirlas una vez que estén listas.", "Hecha"],
  ["HU6", "Como usuario escritor, quiero subir un capítulo a una de mis historias para agregar y actualizar mi contenido.", "Hecha"],
  ["HU7", "Como usuario, quiero seguir a un escritor para que me lleguen notificaciones de las actualizaciones de sus historias.", "Hecha"],
  ["HU8", "Como usuario lector, quiero leer historias para entretenerme.", "Hecha"],
  ["HU9", "Como usuario lector, quiero guardar una historia en mi biblioteca para poder leerla más tarde y retomarla donde la dejé.", "Hecha"],
  ["HU10", "Como usuario escritor, quiero poder editar capítulos de mis historias para mejorar la escritura.", "Hecha"],
  ["HU11", "Como usuario escritor, quiero tener un borrador de la historia para tenerla lista cuando la quiera publicar.", "Hecha"],
  ["HU12", "Como usuario lector, quiero que haya un sistema de etiquetas para poder buscar historias con contenidos que me gustan.", "Hecha"],
  ["HU13", "Como usuario lector, quiero comentar capítulos para hacerle saber al autor qué pienso de ellos.", "Hecha"],
  ["HU14", "Como usuario lector, quiero ver qué historias que sigo tienen capítulos nuevos para saber qué leer sin revisar cada historia.", "Hecha"],
  ["HU15", "Como usuario, quiero editar mi perfil con un nombre para mostrar, una descripción y una foto para que los demás lectores sepan quién está detrás de mis historias y comentarios.", "Hecha"],
  ["HU16", "Como usuario, quiero cambiar mi nombre de usuario y mi contraseña para mantener mi cuenta al día y segura.", "Hecha"],
  ["HU17", "Como usuario lector, quiero buscar historias por texto, filtrarlas y ordenarlas para encontrar rápido algo que me apetezca leer.", "Hecha"],
  ["HU18", "Como usuario escritor, quiero subir una portada para mi historia para que llame la atención en los listados.", "Hecha"],
  ["HU19", "Como usuario lector, quiero marcar historias como favoritas y decidir si se muestran en mi perfil para guardar y recomendar las que más me gustaron.", "Hecha"],
  ["HU20", "Como usuario lector, quiero ver las historias que leí recientemente aunque no las siga para volver a una que empecé sin haberla guardado.", "Hecha"],
  ["HU21", "Como usuario, quiero ver el perfil público de un autor con sus historias para descubrir más de lo que escribe.", "Hecha"],
  ["HU22", "Como usuario, quiero recibir notificaciones cuando respondan a mis comentarios, comenten en mis capítulos, me sigan o un autor que sigo publique una historia nueva, para enterarme de lo que pasa sin revisar cada página.", "Hecha"],
  ["HU23", "Como usuario, quiero reportar una historia o un capítulo que incumpla las normas para que el equipo de moderación lo revise.", "Hecha"],
  ["HU24", "Como moderador, quiero revisar los reportes, ocultar historias y suspender cuentas para mantener la plataforma segura y dentro de las normas.", "Hecha"],
  ["HU25", "Como administrador, quiero cambiar el rol de las cuentas y gestionar los géneros y los idiomas disponibles para organizar el equipo de moderación y el catálogo de la plataforma.", "Hecha"],
  ["HU26", "Como visitante, quiero consultar los términos de uso y la política de privacidad para conocer las normas y cómo se usan mis datos antes de registrarme.", "Hecha"],
  ["HU27", "Como usuario, quiero reportar un comentario que incumpla las normas para que el equipo de moderación lo revise.", "Hecha"],
  ["HU28", "Como moderador, quiero quitar la portada de una historia para retirar una imagen inapropiada sin ocultar toda la historia.", "Product Backlog"],
];

const rf = [
  ["RF-01", "Registrar una cuenta con nombre de usuario, correo, contraseña y aceptación de los términos.", "HU1"],
  ["RF-02", "Iniciar y cerrar sesión; la sesión dura 30 días.", "HU2"],
  ["RF-03", "Editar el perfil: nombre para mostrar, descripción y foto.", "HU15"],
  ["RF-04", "Cambiar el nombre de usuario y la contraseña (pidiendo la actual y cerrando las demás sesiones).", "HU16"],
  ["RF-05", "Crear, editar y borrar historias con título, sinopsis, tipo (original o fanfic), idioma, clasificación por edad, estado y portada opcional.", "HU5, HU18"],
  ["RF-06", "Asignar a cada historia hasta 3 géneros, en el orden que elija el autor.", "HU3"],
  ["RF-07", "Asignar hasta 20 etiquetas ordenables y ver las historias de una etiqueta.", "HU12"],
  ["RF-08", "Exigir al menos una advertencia de contenido por historia («ninguna», «el autor prefiere no advertir» o advertencias concretas).", "HU4"],
  ["RF-09", "Guardar historias como borrador; la historia se publica al publicar su primer capítulo, que necesita al menos 100 palabras, y la sinopsis al menos 20.", "HU11"],
  ["RF-10", "Escribir, editar, publicar, devolver a borrador, reordenar y borrar capítulos.", "HU6, HU10"],
  ["RF-11", "Explorar historias con búsqueda por texto, filtros por géneros, tipo, etiquetas incluidas o excluidas, advertencias y fechas, y varios órdenes.", "HU3, HU4, HU12, HU17"],
  ["RF-12", "Leer historias y capítulos publicados sin necesidad de cuenta.", "HU8"],
  ["RF-13", "Comentar capítulos, responder a un comentario, y editar o borrar los propios comentarios.", "HU13"],
  ["RF-14", "Seguir historias en una biblioteca que muestra los capítulos sin leer y los nuevos, y retomar la lectura desde la columna lateral.", "HU9, HU14"],
  ["RF-15", "Marcar historias como favoritas y decidir si las favoritas se muestran en el perfil.", "HU19"],
  ["RF-16", "Ver las historias leídas recientemente que no se siguen.", "HU20"],
  ["RF-17", "Ver el perfil público de un autor con sus historias publicadas, su número de seguidores y, si son públicas, sus favoritas.", "HU21"],
  ["RF-18", "Seguir o dejar de seguir a un autor desde su perfil (nunca a uno mismo).", "HU7"],
  ["RF-19", "Recibir notificaciones de las respuestas a los comentarios propios, de los comentarios en los capítulos propios, de los seguidores nuevos y de las historias nuevas de los autores seguidos, con el número sin leer en la cabecera.", "HU7, HU22"],
  ["RF-20", "Reportar una historia o un capítulo publicados, o el comentario de otra persona.", "HU23, HU27"],
  ["RF-21", "Moderar: revisar la cola de reportes, ocultar o volver a mostrar historias, borrar comentarios reportados, descartar reportes, suspender cuentas y consultar el registro de acciones.", "HU24, HU27"],
  ["RF-22", "Administrar: cambiar el rol de las cuentas y gestionar los géneros y los idiomas disponibles.", "HU25"],
  ["RF-23", "Consultar los términos de uso y la política de privacidad.", "HU26"],
];

const rnf = [
  ["RNF-01", "Seguridad", "Contraseñas con Argon2id, sesiones con token aleatorio guardado como hash, protección contra peticiones entre sitios y respuestas 404 que no revelan contenido privado."],
  ["RNF-02", "Mejora progresiva", "Toda página y todo formulario funcionan sin JavaScript; htmx y Alpine.js solo mejoran la experiencia."],
  ["RNF-03", "Adaptabilidad", "La interfaz se adapta a móvil y escritorio; en pantallas estrechas la columna lateral pasa a un panel desplegable."],
  ["RNF-04", "Rendimiento", "Imágenes servidas desde la CDN en tamaños fijos y en el formato que acepta el navegador; búsqueda apoyada en índices; con htmx se envían fragmentos en vez de páginas completas."],
  ["RNF-05", "Usabilidad y accesibilidad", "HTML semántico, estados indicados con atributos ARIA y respeto de la preferencia de movimiento reducido del sistema."],
  ["RNF-06", "Internacionalización", "Las URL están en inglés y son iguales para todos; la interfaz está en español y preparada para traducirse; las historias pueden estar en varios idiomas."],
  ["RNF-07", "Integridad de los datos", "La base de datos impone las reglas con restricciones CHECK, UNIQUE y claves foráneas, además de la validación en el servidor."],
  ["RNF-08", "Mantenibilidad", "Código organizado por funcionalidades, pruebas unitarias y de integración, y diagramas que se actualizan junto con el código."],
  ["RNF-09", "Portabilidad", "Un solo binario con los archivos estáticos incluidos; la configuración se lee de variables de entorno."],
];

const catalogo = [
  ["CU-01", "Explorar historias (buscar, filtrar y ordenar)", "Visitante", "`GET /stories`"],
  ["CU-02", "Ver las novedades", "Visitante", "columna lateral"],
  ["CU-03", "Ver una historia", "Visitante", "`GET /stories/{id}/{slug}`"],
  ["CU-04", "Leer un capítulo y ver sus comentarios", "Visitante", "`GET /stories/{id}/{slug}/chapters/{id}`"],
  ["CU-05", "Ver las historias de una etiqueta", "Visitante", "`GET /tags/{slug}`"],
  ["CU-06", "Ver el perfil de un autor, sus seguidores y sus favoritas públicas", "Visitante", "`GET /users/{username}`"],
  ["CU-07", "Consultar términos y privacidad", "Visitante", "`GET /terms`, `GET /privacy`"],
  ["CU-08", "Crear una cuenta", "Visitante", "`/register`"],
  ["CU-09", "Iniciar y cerrar sesión", "Visitante / Lector", "`/login`, `POST /logout`"],
  ["CU-10", "Editar el perfil y la foto", "Lector", "`/settings/profile`"],
  ["CU-11", "Cambiar el nombre de usuario o la contraseña", "Lector", "`/settings/account`"],
  ["CU-12", "Comentar, responder, editar o borrar comentarios", "Lector", "`POST /chapters/{id}/comments`, `/comments/{id}/…`"],
  ["CU-13", "Añadir o quitar de la biblioteca", "Lector", "`POST /stories/{id}/library`"],
  ["CU-14", "Ver la biblioteca, las favoritas y el historial", "Lector", "`/library`, `/library/favorites`, `/library/history`"],
  ["CU-15", "Marcar o desmarcar una favorita", "Lector", "`POST /stories/{id}/favorite`"],
  ["CU-16", "Seguir o dejar de seguir a un autor", "Lector", "`POST /users/{username}/follow`"],
  ["CU-17", "Ver sus notificaciones", "Lector", "`GET /notifications`"],
  ["CU-18", "Reportar una historia, un capítulo o un comentario", "Lector", "`/reports/new`"],
  ["CU-19", "Ver sus historias", "Autor", "`GET /my/stories`"],
  ["CU-20", "Crear, editar o borrar una historia", "Autor", "`/stories/new`, `/stories/{id}/edit`, `/stories/{id}/delete`"],
  ["CU-21", "Escribir, editar o borrar un capítulo", "Autor", "`/stories/{id}/chapters/new`, `/chapters/{id}/edit`"],
  ["CU-22", "Publicar o reordenar capítulos", "Autor", "`POST /chapters/{id}/publish`, `POST /chapters/{id}/move`"],
  ["CU-23", "Revisar la cola y el registro de moderación", "Moderador", "`GET /moderation`, `GET /moderation/log`"],
  ["CU-24", "Ocultar una historia o descartar sus reportes", "Moderador", "`/moderation/stories/{id}`"],
  ["CU-25", "Borrar un comentario reportado o descartar su reporte", "Moderador", "`POST /moderation/comments/{id}/delete`, `POST /moderation/comment-reports/{id}/dismiss`"],
  ["CU-26", "Suspender o reactivar una cuenta", "Moderador", "`/moderation/users/{username}`"],
  ["CU-27", "Cambiar el rol de una cuenta", "Administrador", "`POST /moderation/users/{username}/role`"],
  ["CU-28", "Gestionar géneros e idiomas", "Administrador", "`/admin/genres`, `/admin/languages`"],
];

function especificacion(tituloCU, filas) {
  return tabla(tituloCU, [["Elemento", 2300], ["Descripción", 7060]], filas, { sombraPrimera: true });
}

const requerimientos = [
  H1("Requerimientos y casos de uso"),
  H2("Historias de usuario"),
  P("Los requerimientos partieron de las historias de usuario del tablero de Trello, escritas con el formato «como… quiero… para…» y repartidas entre el Product Backlog y la lista de terminadas (Tabla 3)."),
  ...tabla("Historias de usuario del proyecto", [["ID", 900], ["Historia de usuario", 6660], ["Estado", 1800]], hu, {
    nota: "Estado en el tablero «YorTale - Desarrollo» el 7 de diciembre de 2026.",
  }),
  H2("Requerimientos funcionales"),
  ...tabla("Requerimientos funcionales", [["ID", 1000], ["Requerimiento", 6760], ["Historia", 1600]], rf, {
    nota: "Cada requerimiento indica las historias de usuario de las que proviene.",
  }),
  H2("Requerimientos no funcionales"),
  ...tabla("Requerimientos no funcionales", [["ID", 1100], ["Atributo", 2000], ["Requerimiento", 6260]], rnf),
  H2("Catálogo de casos de uso"),
  P("La Tabla 6 resume los casos de uso del sistema, el actor principal de cada uno y la ruta por la que se accede. Los diagramas correspondientes están en la sección Diagramas de casos de uso."),
  ...tabla("Catálogo de casos de uso", [["ID", 900], ["Caso de uso", 3700], ["Actor", 1500], ["Ruta", 3260]], catalogo),
  H2("Especificación de casos de uso principales"),
  P("Las Tablas 7 a 9 detallan tres casos de uso representativos: uno del autor, uno del lector y uno de la moderación."),
  ...especificacion("Especificación del caso de uso CU-22: Publicar un capítulo", [
    ["Actor", "Autor."],
    ["Precondiciones", "El autor inició sesión y el capítulo pertenece a una de sus historias."],
    ["Flujo principal", "1. El autor marca «Publicar» al escribir o editar el capítulo, o pulsa el botón de publicar en la lista de capítulos.\n2. El sistema comprueba que el capítulo tenga al menos 100 palabras y que la sinopsis de la historia tenga al menos 20.\n3. El sistema coloca el capítulo justo después del último capítulo publicado.\n4. Si es el primer capítulo publicado, la historia deja de ser borrador y pasa a «en curso».\n5. El sistema actualiza la fecha del último capítulo de la historia y muestra la lista de capítulos."],
    ["Flujos alternativos", "2a. El capítulo tiene menos de 100 palabras o la sinopsis menos de 20: el sistema muestra el error junto al campo y no publica.\n— Devolver a borrador: solo el último capítulo publicado puede volver a borrador."],
    ["Postcondiciones", "El capítulo es visible para los lectores y cuenta como capítulo nuevo en las bibliotecas de quienes siguen la historia."],
  ]),
  ...especificacion("Especificación del caso de uso CU-04: Leer un capítulo", [
    ["Actor", "Visitante (o cualquier usuario con sesión)."],
    ["Precondiciones", "La historia y el capítulo están publicados y la historia no está oculta (su autor y el equipo de moderación sí pueden ver una historia oculta)."],
    ["Flujo principal", "1. El lector abre una historia y elige un capítulo.\n2. El sistema muestra el texto, los enlaces al capítulo anterior y al siguiente, y los comentarios del capítulo.\n3. Si el lector tiene sesión y no es el autor, el sistema registra el capítulo como el último leído y, si es la primera vez que lee la historia, suma un lector a su contador."],
    ["Flujos alternativos", "1a. La URL tiene un slug antiguo o incorrecto: el sistema redirige (301) a la URL correcta.\n1b. La historia es un borrador o está oculta y el lector no puede verla: el sistema responde 404."],
    ["Postcondiciones", "El progreso del lector queda guardado y su biblioteca muestra los capítulos que le faltan por leer."],
  ]),
  ...especificacion("Especificación del caso de uso CU-24: Ocultar una historia", [
    ["Actor", "Moderador (o administrador)."],
    ["Precondiciones", "El usuario tiene rol de moderador o administrador y la historia tiene reportes abiertos."],
    ["Flujo principal", "1. El moderador abre la cola de reportes, ordenada por la historia que más espera.\n2. Elige una historia y revisa sus reportes y su historial de acciones.\n3. Escribe un motivo y oculta la historia.\n4. En una misma transacción, el sistema marca la historia como oculta, cierra sus reportes abiertos como resueltos y registra la acción en `moderation_actions`."],
    ["Flujos alternativos", "3a. El moderador descarta los reportes sin ocultar la historia (también queda registrado).\n3b. El moderador vuelve a mostrar una historia que estaba oculta."],
    ["Postcondiciones", "La historia desaparece de la exploración, de las etiquetas y del perfil del autor, y responde 404 a los demás; su autor la sigue viendo con un aviso y el motivo."],
  ]),
];

const prototipado = [
  H1("Prototipado"),
  P(["El prototipo de la interfaz se diseñó en Figma antes de empezar a programar, para acordar la estructura de las páginas principales y el estilo visual del sitio. Se puede consultar en ", enlace("el archivo de Figma del proyecto", URL_FIGMA), "."]),
  H2("Del prototipo al diseño final"),
  P("La aplicación no reproduce el prototipo tal cual: se usó el diseño final porque, durante el desarrollo, el alcance y los requisitos de la interfaz cambiaron en los puntos siguientes."),
  ...vinetas([
    "**El alcance creció después del prototipo.** La biblioteca con el progreso de lectura, las favoritas, el historial, la columna lateral con la historia en curso y las novedades, los filtros de exploración y las páginas de moderación no existían cuando se hizo el prototipo, y la distribución de las páginas tuvo que hacerles sitio.",
    "**Todo tenía que funcionar sin JavaScript.** Los menús, el panel lateral en móvil y los filtros se construyeron con elementos nativos del navegador (como `details` y `summary`), lo que condicionó su forma y su comportamiento.",
    "**La lectura manda.** La página de cada capítulo usa una tipografía con serifa, una columna estrecha y sin columna lateral, para leer textos largos con comodidad; el resto de la interfaz usa una tipografía sin serifa.",
    "**Pensado para móvil desde el principio.** Por debajo de cierto ancho, la columna lateral pasa a un panel desplegable bajo la cabecera, y el buscador se mantiene visible en todos los tamaños.",
    "**Un sistema de colores único.** Los colores se definieron como variables de diseño (una paleta base y alias con significado, como fondo, superficie, texto o enlace), con un tema oscuro cálido y un acento coral. Las historias sin portada muestran una portada generada con el título sobre uno de seis degradados de la misma paleta.",
  ]),
  P("Las Figuras 3 a 5 muestran el diseño final de la página de una historia, de la lectura de un capítulo y de la versión móvil."),
  ...figura("Diseño final: página de una historia", "app-historia.png", { maxH: 560, nota: "Captura de la aplicación en funcionamiento, sin la columna lateral." }),
  ...figura("Diseño final: lectura de un capítulo", "app-capitulo.png", { maxH: 520, nota: "La lectura usa una columna estrecha con tipografía con serifa y no muestra la columna lateral." }),
  ...figura("Diseño final en un teléfono", "app-movil.png", { maxH: 560, nota: "Ancho de 390 píxeles. La columna lateral queda recogida en el panel «Biblioteca y Explorar»." }),
];

const casosDeUso = [
  H1("Diagramas de casos de uso"),
  P("Los diagramas siguen la notación UML. Cada actor es un monigote fuera del sistema y cada caso de uso es un óvalo dentro de él; una línea continua une al actor con lo que puede hacer. Las flechas punteadas `«include»` indican un comportamiento que siempre ocurre como parte del caso base, y las `«extend»`, un comportamiento que ocurre solo a veces y que extiende al caso al que apuntan. Como el sistema tiene muchos casos de uso, se dividen por área."),
  H2("Actores"),
  P("La Figura 6 muestra los cinco actores y su generalización: cada actor puede hacer todo lo que hace el anterior, más lo suyo. El Lector no es un rol aparte, sino cualquier usuario con sesión, y el Autor es ese mismo usuario cuando escribe: cualquier cuenta puede escribir, incluidas las de moderación. Crear una cuenta e iniciar sesión son exclusivos del Visitante, porque con la sesión iniciada esas páginas redirigen."),
  ...figura("Actores del sistema", "cu-0-actores.svg", { nota: "La flecha de punta hueca es una generalización. Elaboración propia." }),
  H2("Explorar y descubrir"),
  P("Explorar historias es el caso base; buscar por texto, filtrar y ordenar lo extienden, porque el visitante puede usarlos o no (Figura 7)."),
  ...figura("Casos de uso para explorar y descubrir historias", "cu-1-explorar.svg", { maxH: 560 }),
  H2("Leer y acceder"),
  P("Leer un capítulo incluye ver sus comentarios y, solo si hay sesión y quien lee no es el autor, se extiende con el registro del progreso (Figura 8)."),
  ...figura("Casos de uso para leer y acceder", "cu-2-leer.svg", { maxH: 620 }),
  H2("Cuenta"),
  ...figura("Casos de uso de la cuenta", "cu-3-cuenta.svg", { maxH: 560, nota: "Cambiar la contraseña siempre pide la actual y cierra las sesiones de los demás dispositivos." }),
  H2("Comentarios, biblioteca, seguimiento y notificaciones"),
  P("La biblioteca, seguir leyendo y el historial incluyen el cálculo de los capítulos sin leer y nuevos, que se hace en la base de datos cada vez que se consultan (Figura 10). Ver las notificaciones incluye marcarlas como leídas. Los capítulos nuevos de las historias seguidas no se notifican, porque ya los muestra la biblioteca."),
  ...figura("Casos de uso de comentarios, biblioteca, seguimiento y notificaciones", "cu-4-comentarios-biblioteca.svg", { maxH: 720 }),
  H2("Escritura"),
  P("Elegir géneros, etiquetas, idioma y advertencias forma parte de crear y de editar una historia; la portada es opcional. Publicar un capítulo puede hacerse al escribirlo o editarlo, o con su propio botón, por eso es a la vez una extensión y un caso asociado al autor (Figura 11)."),
  ...figura("Casos de uso de escritura", "cu-5-escritura.svg", { maxH: 720 }),
  H2("Moderación y administración"),
  P("Ocultar o volver a mostrar una historia, descartar reportes, borrar un comentario ajeno, suspender o reactivar una cuenta y cambiar un rol incluyen siempre el registro de la acción, en la misma transacción que el cambio (Figura 12). Al borrar un comentario, el registro guarda una copia de su texto y se cierran los reportes que tenía; sus respuestas se conservan. Si quien lo borra es su autor o el autor de la historia, es un borrado normal y no se registra, aunque tenga rol de moderación."),
  ...figura("Casos de uso de moderación y administración", "cu-6-moderacion.svg", {
    maxH: 720,
    nota: "Un moderador solo suspende a usuarios normales y como mucho 30 días; un administrador también suspende a moderadores y cambia roles, nunca el suyo.",
  }),
];

const mrIntro = [
  H1("Modelo relacional"),
  P("La base de datos tiene 17 tablas en PostgreSQL. Los diagramas muestran solo las claves primarias (PK) y foráneas (FK) de cada tabla y las relaciones entre ellas, con la notación pata de gallo (Figura 13). Cada línea es una clave foránea: el extremo de la tabla referenciada indica «exactamente uno» o, si la columna admite NULL, «cero o uno», y el extremo de la tabla que contiene la columna indica «cero o muchos». Las relaciones de muchos a muchos están resueltas con tablas intermedias, cuya clave primaria es compuesta (`story_genres`, `story_tags`, `reading_list_items`, `follows` y `reading_progress`)."),
  ...figura("Notación del modelo relacional", "mr-0-leyenda.svg", { maxW: 624, maxH: 180 }),
];

const mrHorizontal = [
  ...figura("Modelo relacional: usuarios, historias y clasificación", "mr-1-usuarios-historias.svg", {
    maxW: 864, maxH: 430,
    nota: "`follows` relaciona a dos usuarios (quién sigue a quién); `story_genres` y `story_tags` resuelven las relaciones de muchos a muchos entre historias y géneros y entre historias y etiquetas.",
  }),
  ...figura("Modelo relacional: comentarios y notificaciones", "mr-2-comentarios-notificaciones.svg", {
    maxW: 864, maxH: 440,
    nota: "`comments.parent_id` apunta a otro comentario de la misma tabla (respuestas); `chapter_id` nulo significa un comentario a la historia completa.",
  }),
  ...figura("Modelo relacional: biblioteca y progreso de lectura", "mr-3-biblioteca.svg", {
    maxW: 864, maxH: 440,
    nota: "Cada usuario tiene como máximo una lista `library` y una `favorites` en `reading_lists`, garantizado por la restricción `UNIQUE (user_id, kind)`.",
  }),
  ...figura("Modelo relacional: moderación", "mr-4-moderacion.svg", { maxW: 864, maxH: 440 }),
];

const pk = [
  ["users", "id", "Simple"], ["sessions", "token_hash", "Simple"],
  ["follows", "(follower_id, followed_id)", "Compuesta"], ["languages", "code", "Simple"],
  ["genres", "id", "Simple"], ["tags", "id", "Simple"], ["stories", "id", "Simple"],
  ["story_genres", "(story_id, genre_id)", "Compuesta"], ["story_tags", "(story_id, tag_id)", "Compuesta"],
  ["chapters", "id", "Simple"], ["comments", "id", "Simple"], ["reading_lists", "id", "Simple"],
  ["reading_list_items", "(list_id, story_id)", "Compuesta"], ["reading_progress", "(user_id, story_id)", "Compuesta"],
  ["notifications", "id", "Simple"], ["reports", "id", "Simple"], ["moderation_actions", "id", "Simple"],
];

const fkFilas = [
  ["sessions", "user_id", "users.id", "No", "Cascada"],
  ["follows", "follower_id", "users.id", "No", "Cascada"],
  ["follows", "followed_id", "users.id", "No", "Cascada"],
  ["stories", "author_id", "users.id", "No", "Cascada"],
  ["stories", "language", "languages.code", "No", "Restringe"],
  ["story_genres", "story_id", "stories.id", "No", "Cascada"],
  ["story_genres", "genre_id", "genres.id", "No", "Cascada"],
  ["story_tags", "story_id", "stories.id", "No", "Cascada"],
  ["story_tags", "tag_id", "tags.id", "No", "Cascada"],
  ["chapters", "story_id", "stories.id", "No", "Cascada"],
  ["comments", "user_id", "users.id", "Sí", "Pone NULL"],
  ["comments", "story_id", "stories.id", "No", "Cascada"],
  ["comments", "chapter_id", "chapters.id", "Sí", "Cascada"],
  ["comments", "parent_id", "comments.id", "Sí", "Cascada"],
  ["reading_lists", "user_id", "users.id", "No", "Cascada"],
  ["reading_list_items", "list_id", "reading_lists.id", "No", "Cascada"],
  ["reading_list_items", "story_id", "stories.id", "No", "Cascada"],
  ["reading_progress", "user_id", "users.id", "No", "Cascada"],
  ["reading_progress", "story_id", "stories.id", "No", "Cascada"],
  ["reading_progress", "chapter_id", "chapters.id", "Sí", "Pone NULL"],
  ["notifications", "user_id", "users.id", "No", "Cascada"],
  ["notifications", "actor_id", "users.id", "Sí", "Pone NULL"],
  ["notifications", "story_id", "stories.id", "Sí", "Cascada"],
  ["notifications", "chapter_id", "chapters.id", "Sí", "Cascada"],
  ["notifications", "comment_id", "comments.id", "Sí", "Cascada"],
  ["reports", "reporter_id", "users.id", "Sí", "Pone NULL"],
  ["reports", "story_id", "stories.id", "Sí", "Cascada"],
  ["reports", "chapter_id", "chapters.id", "Sí", "Cascada"],
  ["reports", "comment_id", "comments.id", "Sí", "Cascada"],
  ["reports", "reviewed_by", "users.id", "Sí", "Pone NULL"],
  ["moderation_actions", "moderator_id", "users.id", "Sí", "Pone NULL"],
  ["moderation_actions", "target_user_id", "users.id", "Sí", "Pone NULL"],
  ["moderation_actions", "story_id", "stories.id", "Sí", "Pone NULL"],
];

const mrTablas = [
  P("Las Tablas 10 y 11 recogen las mismas claves en forma de lista. Todas las tablas del esquema están en uso."),
  ...tabla("Claves primarias", [["Tabla", 3200], ["Clave primaria", 4000], ["Tipo", 2160]],
    pk.map(([t, k, tipo]) => [`\`${t}\``, `\`${k}\``, tipo])),
  ...tabla("Claves foráneas", [["Tabla", 2500], ["Columna", 2000], ["Referencia", 2160], ["Admite NULL", 1250], ["Al borrar la fila referenciada", 1450]],
    fkFilas.map(([t, c, r, n, b]) => [`\`${t}\``, `\`${c}\``, `\`${r}\``, n, b]), {
      nota: "«Cascada» borra también las filas que la referencian; «Pone NULL» conserva la fila y deja la columna vacía (por ejemplo, los comentarios de una cuenta borrada siguen en el hilo); «Restringe» impide borrar un idioma que usa alguna historia.",
    }),
];

const evidencias = [
  H1("Evidencias del desarrollo"),
  H2("Tablero de Trello"),
  P(["El trabajo se organizó en el tablero público ", enlace("«YorTale - Desarrollo»", URL_TRELLO), ", con tres listas: Product Backlog (historias pendientes), Sprint Backlog (las elegidas para la iteración en curso) y Done (las terminadas). Cada tarjeta es una historia de usuario con una lista de comprobación de sus tareas. El 5 de diciembre de 2026 había 26 historias terminadas y 2 en el Product Backlog, con el Sprint Backlog vacío (Figura 18)."]),
  ...figura("Tablero del proyecto en Trello", "trello.png", { maxH: 740, nota: "Captura del 5 de diciembre de 2026." }),
  H2("Repositorio en GitHub"),
  P(["El código fuente está en el repositorio público ", enlace(URL_REPO, URL_REPO), " (Figura 19). Entre el 29 de septiembre y el 7 de diciembre de 2026 se registraron 56 commits, escritos con la convención `tipo: descripción` (`feat`, `docs`, `chore`…) para que el historial se lea como una lista de cambios (Figura 20). El proyecto tiene 102 archivos Go escritos a mano (unas 15 700 líneas, sin contar el código generado por templ), 28 plantillas templ y 31 archivos de pruebas; las pruebas unitarias se ejecutan con `go test ./...` y las de integración prueban los flujos completos contra un esquema temporal de PostgreSQL."]),
  ...figura("Repositorio del proyecto en GitHub", "github.png", { maxH: 460, nota: "Captura del 4 de diciembre de 2026." }),
  ...figura("Historial de commits en GitHub", "github-commits.png", { maxH: 560, nota: "Commits más recientes de la rama main." }),
  H2("Prototipo en Figma"),
  P(["El prototipo está en ", enlace("Figma", URL_FIGMA), "; la sección Prototipado explica por qué la aplicación usa el diseño final en lugar de él."]),
  H2("Aplicación en funcionamiento"),
  P("Las Figuras 21 a 23 muestran otras páginas de la aplicación en funcionamiento, además de las de la sección Prototipado."),
  ...figura("Página de exploración con los filtros abiertos", "app-explorar.png", { maxH: 600, nota: "Captura sin la columna lateral." }),
  ...figura("Perfil público de una autora", "app-perfil.png", { maxH: 560, nota: "Captura sin la columna lateral, vista por un visitante. Bajo los datos de la autora están su número de seguidores y el botón «Seguir», que a un visitante lo lleva a iniciar sesión. Las pestañas «Historias» y «Favoritas» cambian sin recargar la página." }),
  ...figura("Formulario de registro", "app-registro.png", { maxH: 460, nota: "Recorte de la página, sin la cabecera. A la derecha del formulario, unas portadas decorativas y lo que permite una cuenta; en pantallas estrechas esa lista pasa debajo del formulario. La página de inicio de sesión tiene el mismo panel." }),
];

const R = (partes) => new Paragraph({ indent: { left: 720, hanging: 720 }, children: partes.flatMap((p) => (typeof p === "string" ? runs(p) : [p])) });
const referencias = [
  new Paragraph({ heading: HeadingLevel.HEADING_1, pageBreakBefore: true, children: [new TextRun("Referencias")] }),
  R(["Alpine.js. (s.f.). *Alpine.js documentation*. ", enlace("https://alpinejs.dev/", "https://alpinejs.dev/")]),
  R(["Borrero, M. A., Luna, D. A., Valencia, J. D. y Chavarria, K. J. (2026a). *YorTale* [Código fuente]. GitHub. ", enlace(URL_REPO, URL_REPO)]),
  R(["Borrero, M. A., Luna, D. A., Valencia, J. D. y Chavarria, K. J. (2026b). *YorTale* [Prototipo de la interfaz]. Figma. ", enlace(URL_FIGMA, URL_FIGMA)]),
  R(["Borrero, M. A., Luna, D. A., Valencia, J. D. y Chavarria, K. J. (2026c). *YorTale - Desarrollo* [Tablero de Trello]. Trello. ", enlace(URL_TRELLO, URL_TRELLO)]),
  R(["Cloudinary. (s.f.). *Upload API reference*. ", enlace("https://cloudinary.com/documentation/image_upload_api_reference", "https://cloudinary.com/documentation/image_upload_api_reference")]),
  R(["htmx. (s.f.). *Documentation*. ", enlace("https://htmx.org/docs/", "https://htmx.org/docs/")]),
  R(["Neon. (s.f.). *Neon documentation*. ", enlace("https://neon.com/docs", "https://neon.com/docs")]),
  R(["Organization for Transformative Works. (s.f.). *Archive of Our Own*. ", enlace("https://archiveofourown.org/", "https://archiveofourown.org/")]),
  R(["OWASP Foundation. (s.f.). *Password storage cheat sheet*. OWASP Cheat Sheet Series. ", enlace("https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html", "https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html")]),
  R(["PostgreSQL Global Development Group. (s.f.). *Full text search*. En *PostgreSQL documentation*. ", enlace("https://www.postgresql.org/docs/current/textsearch.html", "https://www.postgresql.org/docs/current/textsearch.html")]),
  R(["Royal Road. (s.f.). *Royal Road*. ", enlace("https://www.royalroad.com/", "https://www.royalroad.com/")]),
  R(["templ. (s.f.). *templ documentation*. ", enlace("https://templ.guide/", "https://templ.guide/")]),
  R(["The Go Authors. (s.f.). *net/http package*. Go Packages. ", enlace("https://pkg.go.dev/net/http", "https://pkg.go.dev/net/http")]),
  R(["Wattpad. (s.f.). *Wattpad*. ", enlace("https://www.wattpad.com/", "https://www.wattpad.com/")]),
];

// ---------------------------------------------------------------- documento

const cabecera = () => ({
  default: new Header({ children: [new Paragraph({ alignment: AlignmentType.RIGHT, spacing: { line: 240 }, children: [new TextRun({ children: [PageNumber.CURRENT] })] })] }),
});
const margen = { top: 1440, bottom: 1440, left: 1440, right: 1440, header: 720 };
const vertical = (hijos, extra = {}) => ({
  properties: { page: { size: { width: 12240, height: 15840 }, margin: margen }, ...extra }, headers: cabecera(), children: hijos,
});
const horizontal = (hijos) => ({
  properties: { page: { size: { width: 12240, height: 15840, orientation: PageOrientation.LANDSCAPE }, margin: margen } },
  headers: cabecera(), children: hijos,
});

const numeracion = {
  config: [
    { reference: "vinetas", levels: [{ level: 0, format: LevelFormat.BULLET, text: "•", alignment: AlignmentType.LEFT, style: { paragraph: { indent: { left: 720, hanging: 360 } } } }] },
    ...Array.from({ length: 10 }, (_, i) => ({
      reference: "numeros-" + (i + 1),
      levels: [{ level: 0, format: LevelFormat.DECIMAL, text: "%1.", alignment: AlignmentType.LEFT, style: { paragraph: { indent: { left: 720, hanging: 360 } } } }],
    })),
  ],
};

const doc = new Document({
  creator: integrantes,
  title: titulo,
  description: "Informe del proyecto YorTale",
  // Calcula la página de cada título para escribir el índice ya con sus números (coinciden con LibreOffice).
  pageNumbers: estimatePageNumbers,
  numbering: numeracion,
  styles: {
    default: {
      document: { run: { font: FUENTE, size: 22 }, paragraph: { spacing: { line: 480, before: 0, after: 0 } } },
      heading1: { run: { font: FUENTE, size: 24, bold: true, color: "000000" }, paragraph: { alignment: AlignmentType.CENTER, spacing: { before: 240, after: 0, line: 480 }, keepNext: true } },
      heading2: { run: { font: FUENTE, size: 22, bold: true, color: "000000" }, paragraph: { spacing: { before: 120, after: 0, line: 480 }, keepNext: true } },
      heading3: { run: { font: FUENTE, size: 22, bold: true, italics: true, color: "000000" }, paragraph: { spacing: { before: 120, after: 0, line: 480 }, keepNext: true } },
      hyperlink: { run: { color: "1F5FAD", underline: {} } },
    },
  },
  sections: [
    vertical(portada),
    vertical(indice),
    vertical([...introduccion, ...objetivos, ...problema, ...justificacion, ...arquitectura]),
    horizontal(figuraGeneral),
    vertical([...arquitectura2, ...requerimientos, ...prototipado, ...casosDeUso, ...mrIntro]),
    horizontal(mrHorizontal),
    vertical([...mrTablas, ...evidencias, ...referencias]),
  ],
});

Packer.toBuffer(doc).then((buf) => {
  fs.writeFileSync(SALIDA, buf);
  console.log("escrito", SALIDA);
});
