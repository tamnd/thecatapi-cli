package thecatapi

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring, which need no network. The client's HTTP behaviour is
// covered in thecatapi_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "thecatapi" {
		t.Errorf("Scheme = %q, want thecatapi", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "thecatapi" {
		t.Errorf("Identity.Binary = %q, want thecatapi", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in  string
		typ string
		id  string
	}{
		// 4-char lowercase = breed ID
		{"abys", "breed", "abys"},
		{"siam", "breed", "siam"},
		{"beng", "breed", "beng"},
		// anything else = query
		{"siamese", "query", "siamese"},
		{"persian cat", "query", "persian cat"},
		{"ABYS", "query", "ABYS"},
		{"ab12", "query", "ab12"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify(\"\") should return an error")
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("breed", "abys")
	want := BaseURL + "/v1/breeds/abys"
	if err != nil || got != want {
		t.Errorf("Locate(breed, abys) = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateQuery(t *testing.T) {
	got, err := Domain{}.Locate("query", "siamese")
	if err != nil || got != "https://thecatapi.com" {
		t.Errorf("Locate(query, siamese) = (%q, %v), want (https://thecatapi.com, nil)", got, err)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "x")
	if err == nil {
		t.Error("Locate(unknown, x) should return an error")
	}
}

func TestIsBreedID(t *testing.T) {
	cases := []struct {
		s    string
		want bool
	}{
		{"abys", true},
		{"siam", true},
		{"beng", true},
		{"ABYS", false},  // uppercase
		{"ab12", false},  // digit
		{"abc", false},   // 3 chars
		{"abcde", false}, // 5 chars
		{"ab-y", false},  // hyphen
	}
	for _, tc := range cases {
		if got := isBreedID(tc.s); got != tc.want {
			t.Errorf("isBreedID(%q) = %v, want %v", tc.s, got, tc.want)
		}
	}
}

func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	b := &Breed{ID: "abys", Name: "Abyssinian", Origin: "Egypt"}
	u, err := h.Mint(b)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "thecatapi://breed/abys"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	img := &Image{ID: "3u7", URL: "https://cdn2.thecatapi.com/images/3u7.jpg"}
	uImg, err := h.Mint(img)
	if err != nil {
		t.Fatalf("Mint image: %v", err)
	}
	if want := "thecatapi://image/3u7"; uImg.String() != want {
		t.Errorf("Mint image = %q, want %q", uImg.String(), want)
	}

	got, err := h.ResolveOn("thecatapi", "abys")
	if err != nil || got.String() != "thecatapi://breed/abys" {
		t.Errorf("ResolveOn = (%q, %v), want thecatapi://breed/abys", got.String(), err)
	}
}
