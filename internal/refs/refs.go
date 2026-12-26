// Package refs has what kalka and a plugin say to each other about a
// reference. It depends on nothing, so the checker can use it.
package refs

// Ref is one reference to resolve.
type Ref struct {
	Ref     string `json:"ref"`
	Payload string `json:"payload"`
}

// Snippet is source text; it is shown as text, never as HTML.
type Snippet struct {
	Lang      string `json:"lang,omitempty"`
	StartLine int    `json:"start_line,omitempty"`
	Text      string `json:"text"`
	// Before and After are a few lines around it, for who shows the text
	// in its place; StartLine is the first line of Text.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// Warning is a note about a resolved reference, e.g. that it is stale.
type Warning struct {
	Text string `json:"text"`
}

// Result is a plugin's answer for one reference.
type Result struct {
	Ref      string    `json:"ref"`
	OK       bool      `json:"ok"`
	Error    string    `json:"error,omitempty"`
	Title    string    `json:"title,omitempty"`
	URL      string    `json:"url,omitempty"`
	Status   string    `json:"status,omitempty"`
	Snippet  *Snippet  `json:"snippet,omitempty"`
	Warnings []Warning `json:"warnings,omitempty"`
}
