package collab

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("GET /api/v1/elements/{id}/comments", shared.InTenant(s.listComments))
	mux.HandleFunc("POST /api/v1/elements/{id}/comments", shared.InTenant(s.addComment))
	mux.HandleFunc("PATCH /api/v1/comments/{id}", shared.InTenant(s.editComment))
	mux.HandleFunc("DELETE /api/v1/comments/{id}", shared.InTenant(s.deleteComment))
	mux.HandleFunc("GET /api/v1/elements/{id}/attachments", shared.InTenant(s.listAttachments))
	mux.HandleFunc("POST /api/v1/elements/{id}/attachments", shared.InTenant(s.uploadAttachment))
	mux.HandleFunc("GET /api/v1/attachments/{id}/content", shared.InTenant(s.downloadAttachment))
	mux.HandleFunc("DELETE /api/v1/attachments/{id}", shared.InTenant(s.removeAttachment))
	mux.HandleFunc("GET /api/v1/elements/{id}/watch", shared.InTenant(s.watchStatus))
	mux.HandleFunc("PUT /api/v1/elements/{id}/watch", shared.InTenant(s.watch))
	mux.HandleFunc("DELETE /api/v1/elements/{id}/watch", shared.InTenant(s.unwatch))
	mux.HandleFunc("GET /api/v1/notifications", shared.InTenant(s.listNotifications))
	mux.HandleFunc("GET /api/v1/notifications/count", shared.InTenant(s.countNotifications))
	mux.HandleFunc("POST /api/v1/notifications/{id}/read", shared.InTenant(s.readNotification))
	mux.HandleFunc("POST /api/v1/notifications/read-all", shared.InTenant(s.readAllNotifications))
	mux.HandleFunc("GET /api/v1/me/notification-prefs", shared.InTenant(s.getNotificationPrefs))
	mux.HandleFunc("PUT /api/v1/me/notification-prefs", shared.InTenant(s.setNotificationPrefs))
}
