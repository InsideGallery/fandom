package page

// RevisionLink is the storage representation of a wiki link extracted from revision
// markdown. Minimal by design: target is the markdown reference (the match key), slug
// is the resolved page's URL identity (navigation), label is the display text, and
// resolved flags whether the target page exists. The rendered HTML carries its own
// anchors, so href/title/heading are not duplicated here.
type RevisionLink struct {
	Target   string `bson:"target"`
	Slug     string `bson:"slug"`
	Label    string `bson:"label"`
	Resolved bool   `bson:"resolved"`
}

// RevisionHeading is the storage representation of a markdown heading in a page revision.
type RevisionHeading struct {
	Level int    `bson:"level"`
	Text  string `bson:"text"`
	ID    string `bson:"id"`
}

// RevisionInfoboxItem is the storage representation of a single infobox key/value pair.
type RevisionInfoboxItem struct {
	Key   string `bson:"key"`
	Value string `bson:"value"`
}

// RevisionCoverHero is the storage representation of the cover/hero block.
type RevisionCoverHero struct {
	Title  string `bson:"title"`
	Kicker string `bson:"kicker"`
	Image  string `bson:"image"`
}

// RevisionInfobox is the storage representation of the structured infobox extracted from revision markdown.
type RevisionInfobox struct {
	Items    []RevisionInfoboxItem `bson:"items"`
	Cover    RevisionCoverHero     `bson:"cover"`
	Metadata map[string]any        `bson:"metadata"`
}
