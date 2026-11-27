package stories

import (
	"strings"
	"unicode"
)

// searchQuery es la búsqueda del lector preparada para PostgreSQL.
//
// La sintaxis es la de los buscadores habituales, que entiende websearch_to_tsquery:
//   - perro grande    las dos palabras, en cualquier sitio (título, sinopsis o tags)
//   - "perro grande"  la frase exacta
//   - perro OR gato   cualquiera de las dos
//   - dragón -romance con «dragón» pero sin «romance»
//
// Los operadores no dependen del idioma, porque hay historias en varios: solo OR en mayúsculas es
// una alternativa, como en Google. En minúsculas «or» es una palabra («Now or Never»), y «o» también
// («O Alquimista» en portugués). La coma separa palabras igual que el espacio. Sin comillas ni
// operadores, las historias con las palabras juntas y en ese orden salen primero (ver exploreOrder).
type searchQuery struct {
	// Text es la búsqueda para websearch_to_tsquery: las comas pasan a espacios y, fuera de las
	// comillas, OR queda como operador y «or» en minúsculas va entre comillas, porque
	// websearch_to_tsquery lo tomaría por operador. "" si no hay nada que buscar.
	Text string
	// Plain son las palabras tal cual, separadas por un espacio, cuando la búsqueda no usa
	// comillas ni operadores; "" si los usa. Sirve para dar ventaja a la frase exacta y para
	// tolerar errores de escritura en el título (pg_trgm), que no entienden de operadores:
	// con «dragón -romance», el parecido con el título traería historias con «romance».
	Plain string
}

// parseSearch prepara lo que el lector escribió en el buscador.
func parseSearch(raw string) searchQuery {
	var (
		text      strings.Builder
		words     []string
		word      strings.Builder
		inQuotes  bool
		operators bool
	)
	// endWord cierra la palabra en curso (fuera de comillas) y la pasa a Text y a words.
	endWord := func() {
		w := word.String()
		word.Reset()
		if w == "" {
			return
		}
		quoted := w
		switch {
		case w == "OR":
			operators = true
		case strings.EqualFold(w, "or"):
			quoted = `"` + w + `"` // una palabra, no el operador
		case strings.HasPrefix(w, "-"):
			operators = true
		}
		if text.Len() > 0 {
			text.WriteByte(' ')
		}
		text.WriteString(quoted)
		words = append(words, w)
	}

	for _, r := range raw {
		switch {
		case r == '"':
			endWord()
			operators = true
			if !inQuotes && text.Len() > 0 {
				text.WriteByte(' ')
			}
			text.WriteRune(r)
			inQuotes = !inQuotes
		case inQuotes:
			text.WriteRune(r)
		case r == ',' || unicode.IsSpace(r):
			endWord()
		default:
			word.WriteRune(r)
		}
	}
	endWord()
	if inQuotes {
		text.WriteRune('"') // comillas sin cerrar: la frase llega hasta el final
	}

	q := searchQuery{Text: strings.TrimSpace(text.String())}
	if strings.Trim(q.Text, `" `) == "" {
		return searchQuery{}
	}
	if !operators {
		q.Plain = strings.Join(words, " ")
	}
	return q
}
