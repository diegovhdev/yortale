package stories

import "testing"

func TestParseSearch(t *testing.T) {
	tests := []struct {
		raw  string
		want searchQuery
	}{
		{"", searchQuery{}},
		{"  ,  ", searchQuery{}},
		{`""`, searchQuery{}},
		{"dragón", searchQuery{Text: "dragón", Plain: "dragón"}},
		{"perro grande", searchQuery{Text: "perro grande", Plain: "perro grande"}},
		// La coma separa igual que el espacio.
		{"perro, grande", searchQuery{Text: "perro grande", Plain: "perro grande"}},
		{"perro,grande,", searchQuery{Text: "perro grande", Plain: "perro grande"}},
		// Con comillas es una frase exacta, y dentro de ellas la coma y la «o» no se tocan.
		{`"perro grande"`, searchQuery{Text: `"perro grande"`}},
		{`"blanco OR negro", gato`, searchQuery{Text: `"blanco OR negro" gato`}},
		{`dragón "la princesa`, searchQuery{Text: `dragón "la princesa"`}},
		// Solo OR en mayúsculas es una alternativa; «or», «o» y «u» son palabras.
		{"perro OR gato", searchQuery{Text: "perro OR gato"}},
		{"now or never", searchQuery{Text: `now "or" never`, Plain: "now or never"}},
		{"Now Or Never", searchQuery{Text: `Now "Or" Never`, Plain: "Now Or Never"}},
		{"paulo o alquimista", searchQuery{Text: "paulo o alquimista", Plain: "paulo o alquimista"}},
		// El guion delante excluye; dentro de una palabra no.
		{"dragón -romance", searchQuery{Text: "dragón -romance"}},
		{"slow-burn", searchQuery{Text: "slow-burn", Plain: "slow-burn"}},
	}
	for _, tt := range tests {
		if got := parseSearch(tt.raw); got != tt.want {
			t.Errorf("parseSearch(%q) = %+v, quiero %+v", tt.raw, got, tt.want)
		}
	}
}
