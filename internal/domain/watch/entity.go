package watch

import "time"

// Watch is a single page-follow record linking an account to a page.
type Watch struct {
	ID        string    `json:"_id,omitempty" bson:"_id"`
	AccountID string    `json:"account_id" bson:"account_id"`
	PageID    string    `json:"page_id" bson:"page_id"`
	CreatedAt time.Time `json:"created_at" bson:"created_at"`
}
