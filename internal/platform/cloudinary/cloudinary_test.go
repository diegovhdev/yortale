package cloudinary

import "testing"

func TestNew(t *testing.T) {
	c, err := New("cloudinary://123:abc@demo", "/dev/")
	if err != nil {
		t.Fatal(err)
	}
	if c.cloud != "demo" || c.key != "123" || c.secret != "abc" || c.folder != "dev" {
		t.Errorf("New = %+v", c)
	}
	for _, bad := range []string{"", "https://123:abc@demo", "cloudinary://demo", "cloudinary://123@demo", "cloudinary://:abc@demo"} {
		if _, err := New(bad, ""); err == nil {
			t.Errorf("New(%q) no dio error", bad)
		}
	}
}

// El ejemplo de la documentación de Cloudinary («Generating authentication signatures»).
func TestSign(t *testing.T) {
	params := map[string]string{
		"eager":     "w_400,h_300,c_pad|w_260,h_200,c_crop",
		"public_id": "sample_image",
		"timestamp": "1315060510",
		"api_key":   "1234",
		"file":      "x",
	}
	got := sign(params, "abcd")
	if want := "bfd09f95f331f558cbd1320e67aa8d488770583e"; got != want {
		t.Errorf("sign = %s, quiero %s", got, want)
	}
}

func TestVariant(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://res.cloudinary.com/demo/image/upload/dev/covers/abc",
			"https://res.cloudinary.com/demo/image/upload/f_auto/t_cover_sm/dev/covers/abc"},
		{"https://example.com/image/upload/x", "https://example.com/image/upload/x"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := Variant(tt.in, "cover_sm"); got != tt.want {
			t.Errorf("Variant(%q) = %q, quiero %q", tt.in, got, tt.want)
		}
	}
}
