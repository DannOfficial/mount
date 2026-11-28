package commands

import "testing"

func TestStripPrefixLiteralDot(t *testing.T) {
	body, used, ok := StripPrefix(".menu", ".")
	if !ok || used != "." || body != "menu" {
		t.Fatalf("got body=%q used=%q ok=%t", body, used, ok)
	}
}
func TestStripPrefixRegexCharacterClass(t *testing.T) {
	for _, prefix := range []string{".", "#", "!", "/", "$"} {
		body, used, ok := StripPrefix(prefix+"ping", "^[./!#$%&?]")
		if !ok || used != prefix || body != "ping" {
			t.Fatalf("prefix %q: body=%q used=%q ok=%t", prefix, body, used, ok)
		}
	}
	if _, _, ok := StripPrefix("xping", "^[./!#$%&?]"); ok {
		t.Fatal("unexpected regex match")
	}
}
func TestStripPrefixRegexGeneral(t *testing.T) {
	body, used, ok := StripPrefix("bot:ping", `^bot:`)
	if !ok || used != "bot:" || body != "ping" {
		t.Fatalf("body=%q used=%q ok=%t", body, used, ok)
	}
}
func TestDisplayPrefixForRegex(t *testing.T) {
	if got := NewRegistry("^[./!#$%&?]").DisplayPrefix(); got != "." {
		t.Fatalf("got %q", got)
	}
}

func TestDisplayPrefixSimpleRegex(t *testing.T) {
	if got := NewRegistry(`^#`).DisplayPrefix(); got != "#" {
		t.Fatalf("got %q", got)
	}
	if got := NewRegistry(`^\.`).DisplayPrefix(); got != "." {
		t.Fatalf("got %q", got)
	}
}

func TestCommandCategoriesCoverBuiltInFeatures(t *testing.T) {
	cases := map[string]string{
		"tiktok":        "Downloader",
		"groupapprove":  "Group & Moderasi",
		"setgroupname":  "Group & Moderasi",
		"addproduk":     "Store",
		"daily":         "RPG",
		"werewolf":      "Games",
		"reloadplugins": "Owner",
		"calc":          "Tools",
	}
	for command, want := range cases {
		if got := CategoryForCommand(command); got != want {
			t.Errorf("CategoryForCommand(%q) = %q, want %q", command, got, want)
		}
	}
}

func TestRegistryRemoveAndUpdateMetadata(t *testing.T) {
	r := NewRegistry(".")
	r.Register(Command{Name: "hello", Aliases: []string{"hi"}, Description: "old", Category: "General", Handler: func(*Context) error { return nil }})
	if !r.UpdateMetadata("hi", "new description", "Custom") {
		t.Fatal("expected metadata update through alias")
	}
	cmd, ok := r.Get("hello")
	if !ok || cmd.Description != "new description" || cmd.Category != "Custom" {
		t.Fatalf("unexpected updated command: %#v, ok=%t", cmd, ok)
	}
	if !r.Remove("hi") {
		t.Fatal("expected remove through alias")
	}
	if _, ok := r.Get("hello"); ok {
		t.Fatal("canonical command still registered after remove")
	}
	if _, ok := r.Get("hi"); ok {
		t.Fatal("alias still registered after remove")
	}
}

func TestSuggestClosestCommand(t *testing.T) {
	r := NewRegistry(".")
	r.Register(Command{Name: "menu", Handler: func(*Context) error { return nil }})
	r.Register(Command{Name: "ping", Handler: func(*Context) error { return nil }})
	if got := r.Suggest("meny", 2); got != "menu" {
		t.Fatalf("Suggest(meny) = %q, want menu", got)
	}
	if got := r.Suggest("unrelated", 2); got != "" {
		t.Fatalf("Suggest(unrelated) = %q, want empty", got)
	}
}

func TestSuggestBySimilarity_PrefixTypo(t *testing.T) {
	r := NewRegistry(".")
	r.Register(Command{Name: "menu", Aliases: []string{"help", "allmenu"}, Handler: func(c *Context) error { return nil }})
	r.Register(Command{Name: "ping", Aliases: []string{"latency"}, Handler: func(c *Context) error { return nil }})
	r.Register(Command{Name: "owner", Aliases: nil, Handler: func(c *Context) error { return nil }})

	got := r.SuggestBySimilarity("men", 0.6, 5)
	if len(got) == 0 {
		t.Fatalf("expected at least one suggestion for 'men', got none")
	}
	if got[0].Name != "menu" {
		t.Errorf("top suggestion = %q, want menu", got[0].Name)
	}
}

func TestSuggestBySimilarity_AliasConsidered(t *testing.T) {
	r := NewRegistry(".")
	r.Register(Command{Name: "ping", Aliases: []string{"latency"}, Handler: func(c *Context) error { return nil }})

	got := r.SuggestBySimilarity("latenc", 0.6, 5)
	if len(got) == 0 {
		t.Fatalf("expected a suggestion for 'latenc', got none")
	}
	if got[0].Name != "ping" {
		t.Errorf("alias-driven suggestion should resolve to 'ping', got %q", got[0].Name)
	}
}

func TestSuggestBySimilarity_RejectsLowScore(t *testing.T) {
	r := NewRegistry(".")
	r.Register(Command{Name: "owner", Handler: func(c *Context) error { return nil }})

	got := r.SuggestBySimilarity("zzzzzz", 0.6, 5)
	if len(got) != 0 {
		t.Errorf("expected zero suggestions for clearly unrelated input, got %d", len(got))
	}
}

func TestSuggestExample_IncludesDescription(t *testing.T) {
	r := NewRegistry(".")
	r.Register(Command{Name: "menu", Description: "Tampilkan menu", Handler: func(c *Context) error { return nil }})
	got := r.SuggestExample(".", "menu")
	if got != ".menu  —  Tampilkan menu" {
		t.Errorf("SuggestExample = %q", got)
	}
}

func TestSuggestList_StillWorksForBackwardCompat(t *testing.T) {
	// The legacy SuggestList is still used by callers that did not migrate
	// to SuggestBySimilarity. Keep the test so regressions in either entry
	// point surface immediately.
	r := NewRegistry(".")
	r.Register(Command{Name: "menu", Aliases: []string{"help"}, Handler: func(c *Context) error { return nil }})
	got := r.SuggestList("men", 2, 3)
	if len(got) == 0 {
		t.Fatalf("expected at least one suggestion")
	}
	if got[0] != "menu" {
		t.Errorf("SuggestList[0] = %q, want menu", got[0])
	}
}
