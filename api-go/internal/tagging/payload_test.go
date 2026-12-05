package tagging

import (
	"reflect"
	"slices"
	"testing"
)

func TestPromptItem_HasOnlyTwoFields(t *testing.T) {
	t.Parallel()

	visible := reflect.VisibleFields(reflect.TypeFor[promptItem]())
	fields := make([]string, 0, len(visible))
	for _, f := range visible {
		fields = append(fields, f.Name)
	}
	if want := []string{"N", "Text"}; !slices.Equal(fields, want) {
		t.Errorf("promptItem fields = %v, want %v", fields, want)
	}
}

func TestNewBatch_NumbersAndRedacts(t *testing.T) {
	t.Parallel()

	batch := NewBatch([]string{"Dormer at 12 High Street", "New porch M1 1AE"})

	want := []promptItem{{N: 1, Text: "Dormer at [address]"}, {N: 2, Text: "New porch [address]"}}
	if !slices.Equal(batch.items, want) {
		t.Errorf("items = %+v, want %+v", batch.items, want)
	}
	if batch.Len() != 2 {
		t.Errorf("Len() = %d, want 2", batch.Len())
	}
}
