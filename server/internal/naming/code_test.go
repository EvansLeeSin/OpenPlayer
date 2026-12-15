package naming

import "testing"

func TestStripCode(t *testing.T) {
	cases := []struct{ title, code, want string }{
		{"ADN-584 ADN-584 定年間近の部下が", "ADN-584", "定年間近の部下が"},
		{"SONE-263 数週間の入院で", "SONE-263", "数週間の入院で"},
		{"[MIDE-070] またがり淫語", "MIDE-070", "またがり淫語"},
		{"SONE-785-C 新人", "SONE-785", "新人"},
		{"adn584 タイトル", "ADN-584", "タイトル"},
		{"ADN-584", "ADN-584", "ADN-584"},
		{"ADN-5840 別作品", "ADN-584", "ADN-5840 別作品"},
		{"Fight Club", "", "Fight Club"},
		{"标题 ADN-584", "ADN-584", "标题 ADN-584"},
	}
	for _, c := range cases {
		if got := StripCode(c.title, c.code); got != c.want {
			t.Errorf("StripCode(%q, %q) = %q, want %q", c.title, c.code, got, c.want)
		}
	}
}
