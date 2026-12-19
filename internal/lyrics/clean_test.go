package lyrics

import "testing"

func TestCleanTitle(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "Bohemian Rhapsody - Remastered 2011", want: "Bohemian Rhapsody"},
		{in: "Blinding Lights (Radio Edit)", want: "Blinding Lights"},
		{in: "Stay (feat. Justin Bieber) [Live]", want: "Stay"},
		{in: "Dreams - 2004 Remaster - Single Version", want: "Dreams"},
		{in: "夜に駆ける (feat. Test)", want: "夜に駆ける"},
		{in: "(Live)", want: "(Live)"},
	}

	for _, tc := range tests {
		if got := CleanTitle(tc.in); got != tc.want {
			t.Errorf("CleanTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCleanArtist(t *testing.T) {
	if got := CleanArtist("Daft Punk feat. Pharrell Williams"); got != "Daft Punk" {
		t.Fatalf("got %q", got)
	}
	if got := CleanArtist("YOASOBI"); got != "YOASOBI" {
		t.Fatalf("got %q", got)
	}
}

func TestTitlesAndArtistsMatch(t *testing.T) {
	if !TitlesMatch("Yellow - Remastered", "Yellow") {
		t.Errorf("expected titles to match")
	}
	if TitlesMatch("Yellow", "Fix You") {
		t.Errorf("expected titles not to match")
	}
	if !ArtistsMatch("The Weeknd, Ariana Grande", "The Weeknd") {
		t.Errorf("expected primary artist match")
	}
	if ArtistsMatch("Coldplay", "Radiohead") {
		t.Errorf("expected artists not to match")
	}
}

func TestUnicodeQueryKeyNonCollision(t *testing.T) {
	q1 := Query{Artist: "YOASOBI", Title: "夜に駆ける", DurationSeconds: 261}
	q2 := Query{Artist: "YOASOBI", Title: "アイドル", DurationSeconds: 213}
	if q1.Key() == q2.Key() {
		t.Fatalf("expected distinct unicode keys, got %q", q1.Key())
	}
	if q1.Key() == "yoasobi||261" {
		t.Fatalf("unicode title collapsed to empty: %q", q1.Key())
	}
}
