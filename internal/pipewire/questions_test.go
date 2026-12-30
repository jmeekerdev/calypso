package pipewire

import (
	"bytes"
	"testing"
	"time"

	"github.com/jmeekerdev/calypso/internal/brand"
)

func metadata(id int32, name string) []byte {
	return message(registry, registryGlobal, 0, structure(integer(id), integer(0), text(metadataKind), integer(3), dictionary("object.serial", "9", metadataName, name)))
}

func property(object uint32, instance, value string) []byte {
	return message(object, metadataProperty, 0, structure(integer(0), text(instance), text("Spa:String"), text(value)))
}

func TestQuestionsAreAnswered(t *testing.T) {
	for allowed, word := range map[bool]string{true: "yes", false: "no"} {
		others := append(property(firstMetadata, "app-other-2", asking), property(firstMetadata, "app-notes-1", "no")...)
		address, asked, _ := server(t, append(metadata(5, "default"), metadata(8, brand.Name)...), append(others, property(firstMetadata, "app-notes-1", asking)...), nil)
		questions := make(chan struct{}, 9)
		end, err := Answer(address, "app-notes-1", func() bool {
			questions <- struct{}{}
			return allowed
		})
		if err != nil {
			t.Fatal(err)
		}
		<-asked
		if bind := <-asked; !bytes.Contains(bind, integer(8)) || bytes.Contains(bind, integer(5)) {
			t.Errorf("bound something else: %x", bind)
		}
		select {
		case answer := <-asked:
			if want := message(firstMetadata, metadataSet, 0, structure(integer(0), text("app-notes-1"), text("Spa:String"), text(word))); !bytes.Equal(answer, want) {
				t.Errorf("answered %q, want %q", answer, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no answer")
		}
		if len(questions) != 1 {
			t.Errorf("asked %d times", len(questions))
		}
		end()
	}
}

func TestQuestionsComeAgainWithAnotherWirePlumber(t *testing.T) {
	address, asked, _ := server(t, metadata(8, brand.Name), metadata(9, brand.Name), property(firstMetadata+1, "app-notes-1", asking), nil)
	end, err := Answer(address, "app-notes-1", func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	for range 3 {
		<-asked
	}
	select {
	case answer := <-asked:
		if !bytes.Contains(answer, []byte("yes\x00")) {
			t.Errorf("answered %q", answer)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no answer")
	}
}
