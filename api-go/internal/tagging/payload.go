package tagging

// promptItem is the only application data that reaches the model.
type promptItem struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

// Batch is a set of redacted, numbered descriptions: the only input a Client
// sends to the model.
type Batch struct {
	items []promptItem
}

// NewBatch redacts the descriptions and numbers them from 1 in the given order.
func NewBatch(descriptions []string) Batch {
	items := make([]promptItem, len(descriptions))
	for i, d := range descriptions {
		items[i] = promptItem{N: i + 1, Text: Redact(d)}
	}
	return Batch{items: items}
}

// Len returns the number of descriptions in the batch.
func (b Batch) Len() int {
	return len(b.items)
}
