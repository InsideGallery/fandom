package page

// RevisionLink is the storage representation of a wiki link extracted from revision markdown.
// Bson field names match what mongo-driver v1 produces from pkg/markdown.Link (lowercase field names).
type RevisionLink struct {
	Target   string `bson:"target"`
	Label    string `bson:"label"`
	Slug     string `bson:"slug"`
	Title    string `bson:"title"`
	Href     string `bson:"href"`
	Heading  string `bson:"heading"`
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
