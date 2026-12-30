package menu

import "testing"

func TestAssociationsNameEachEntryOnce(t *testing.T) {
	got := Associations(map[string]string{
		"b.desktop":      "[Desktop Entry]\nMimeType=text/plain;text/html;text/plain;\n",
		"a.desktop":      "[Desktop Entry]\nMimeType=text/plain\n[Desktop Action new]\nMimeType=other/type;\n",
		"hidden.desktop": "[Desktop Entry]\nMimeType=text/plain;\nHidden=true\n",
	})
	if want := "[MIME Cache]\ntext/html=b.desktop;\ntext/plain=a.desktop;b.desktop;\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
