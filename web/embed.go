// Package web contiene las plantillas de la interfaz y los recursos estáticos
// que se incluyen en el ejecutable y se sirven desde el servidor.
package web

import "embed"

// StaticFS incluye la carpeta static dentro del binario compilado,
// así el servidor se despliega como un solo archivo.
//
//go:embed static
var StaticFS embed.FS
