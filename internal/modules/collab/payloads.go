package collab

// Contenuti della storia, del registro e delle notifiche: stesse chiavi di sempre, tipi fissi.

type attachmentActivity struct {
	AttachmentID string `json:"attachment_id"`
	Name         string `json:"name"`
}

type attachmentCreateAudit struct {
	ElementID string `json:"element_id"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Mime      string `json:"mime"`
}

type attachmentRemoveAudit struct {
	ElementID string `json:"element_id"`
	SHA256    string `json:"sha256"`
}

type commentActivity struct {
	CommentID string `json:"comment_id"`
}

type commentAudit struct {
	ElementID string `json:"element_id"`
	Mentions  int    `json:"mentions"`
}

type commentDeleteAudit struct {
	ElementID string `json:"element_id"`
}

type commentNotice struct {
	CommentID string `json:"comment_id"`
	Excerpt   string `json:"excerpt"`
}
