package messages

import (
	"strings"
)

// Message is one in-app message row for a team: what changed, what it is
// about, the sentence Decisions shows, and the page it opens.
type Message struct {
	Kind     Kind   `json:"kind"`
	Ref      string `json:"ref"`
	Sentence string `json:"sentence"`
	// Link is the in-app path the message opens, or "" when the ref names
	// nothing with a page.
	Link string `json:"link"`
}

// Link is the in-app path for a ref: "line:3" opens the policy at that line,
// "proposal:12" the proposal, "run:27" the investigation. Any other ref has
// no page and gives "".
func Link(ref string) string {
	kind, id, ok := strings.Cut(ref, ":")
	if !ok || id == "" || strings.ContainsAny(id, "/?#") {
		return ""
	}
	switch kind {
	case "line":
		return "/policy#line-" + id
	case "proposal":
		return "/proposals/" + id
	case "run":
		return "/investigations/" + id
	}
	return ""
}

// MessageOf builds the in-app message for a decision that fires. It returns
// false when the decision does not fire, so a caller writes a row only for a
// change of state that Decide let through.
func MessageOf(f Fire) (Message, bool) {
	if !f.ShouldFire {
		return Message{}, false
	}
	return Message{
		Kind:     f.Obs.Kind,
		Ref:      f.Obs.Ref,
		Sentence: strings.TrimSpace(f.Obs.Text),
		Link:     Link(f.Obs.Ref),
	}, true
}
