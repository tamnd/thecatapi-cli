package thecatapi

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes The Cat API as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/thecatapi-cli/thecatapi"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// thecatapi:// URIs by routing to the operations Register installs. The same
// Domain also builds the standalone thecatapi binary (see cli.NewApp), so the
// binary and a host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the thecatapi driver.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "thecatapi",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "thecatapi",
			Short:  "A command line for The Cat API.",
			Long: `A command line for The Cat API (api.thecatapi.com).

thecatapi reads public cat data over plain HTTPS, shapes it into clean records,
and prints output that pipes into the rest of your tools. No API key required.`,
			Site: "thecatapi.com",
			Repo: "https://github.com/tamnd/thecatapi-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// breed: get a single breed by ID (seeds the mint index for Breed)
	kit.Handle(app, kit.OpMeta{Name: "breed", Group: "read", Single: true,
		Summary: "Get a cat breed by ID (e.g. abys)", URIType: "breed", Resolver: true,
		Args: []kit.Arg{{Name: "id", Help: "breed ID (e.g. abys)"}}}, getBreed)

	// breeds: list all cat breeds
	kit.Handle(app, kit.OpMeta{Name: "breeds", Group: "read", List: true,
		Summary: "List cat breeds", URIType: "breed"}, listBreeds)

	// search: search breeds by name
	kit.Handle(app, kit.OpMeta{Name: "search", Group: "read", List: true,
		Summary: "Search cat breeds by name", URIType: "breed",
		Args: []kit.Arg{{Name: "query", Help: "breed name to search"}}}, searchBreeds)

	// image: get a single image by ID (seeds the mint index for Image)
	kit.Handle(app, kit.OpMeta{Name: "image", Group: "read", Single: true,
		Summary: "Get a cat image by ID", URIType: "image", Resolver: true,
		Args: []kit.Arg{{Name: "id", Help: "image ID"}}}, getImage)

	// images: fetch cat images, optionally filtered by breed
	kit.Handle(app, kit.OpMeta{Name: "images", Group: "read", List: true,
		Summary: "Fetch cat images", URIType: "image"}, listImages)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type breedInput struct {
	ID     string  `kit:"arg" help:"breed ID (e.g. abys)"`
	Client *Client `kit:"inject"`
}

type imageInput struct {
	ID     string  `kit:"arg" help:"image ID"`
	Client *Client `kit:"inject"`
}

type breedsInput struct {
	Limit  int     `kit:"flag,inherit" help:"max results" default:"20"`
	Client *Client `kit:"inject"`
}

type searchInput struct {
	Query  string  `kit:"arg" help:"breed name to search"`
	Client *Client `kit:"inject"`
}

type imagesInput struct {
	Breed  string  `kit:"flag,name=breed" help:"filter by breed ID (e.g. abys)"`
	Limit  int     `kit:"flag,inherit" help:"max results" default:"10"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func getBreed(ctx context.Context, in breedInput, emit func(*Breed) error) error {
	b, err := in.Client.GetBreed(ctx, in.ID)
	if err != nil {
		return mapErr(err)
	}
	return emit(b)
}

func getImage(ctx context.Context, in imageInput, emit func(*Image) error) error {
	img, err := in.Client.GetImage(ctx, in.ID)
	if err != nil {
		return mapErr(err)
	}
	return emit(img)
}

func listBreeds(ctx context.Context, in breedsInput, emit func(*Breed) error) error {
	breeds, err := in.Client.ListBreeds(ctx, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, b := range breeds {
		if err := emit(b); err != nil {
			return err
		}
	}
	return nil
}

func searchBreeds(ctx context.Context, in searchInput, emit func(*Breed) error) error {
	breeds, err := in.Client.SearchBreeds(ctx, in.Query)
	if err != nil {
		return mapErr(err)
	}
	for _, b := range breeds {
		if err := emit(b); err != nil {
			return err
		}
	}
	return nil
}

func listImages(ctx context.Context, in imagesInput, emit func(*Image) error) error {
	images, err := in.Client.ListImages(ctx, in.Limit, in.Breed)
	if err != nil {
		return mapErr(err)
	}
	for _, img := range images {
		if err := emit(img); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: the URI-native string functions, pure and network-free ---

// Classify turns any accepted input into the canonical (type, id).
// Short breed-like IDs (4 chars, lowercase letters) are classified as "breed";
// everything else is classified as "query".
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("empty thecatapi reference")
	}
	// A breed ID is short (typically 4 chars) and all lowercase letters.
	if isBreedID(input) {
		return "breed", input, nil
	}
	return "query", input, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "breed":
		return BaseURL + "/v1/breeds/" + id, nil
	case "query":
		return "https://thecatapi.com", nil
	default:
		return "", errs.Usage("thecatapi has no resource type %q", uriType)
	}
}

// --- helpers ---

// isBreedID reports whether s looks like a breed short ID:
// 4 characters, all lowercase ASCII letters.
func isBreedID(s string) bool {
	if len(s) != 4 {
		return false
	}
	for _, r := range s {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// mapErr converts a library error into the kit error kind that carries the
// right exit code.
func mapErr(err error) error {
	return err
}
