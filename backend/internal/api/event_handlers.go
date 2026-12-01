package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/markdown"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/reminder"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

type eventResponse struct {
	store.Event
	PublicationState string `json:"publication_state"`
	SpotsRemaining   int    `json:"spots_remaining"`
}

type eventRequest struct {
	Title         string     `json:"title"`
	BannerImage   string     `json:"banner_image"`
	EventDate     string     `json:"event_date"`
	StartTime     string     `json:"start_time"`
	EndTime       string     `json:"end_time"`
	DescriptionMD string     `json:"description_md"`
	Location      string     `json:"location"`
	HostName      string     `json:"host_name"`
	HostContact   string     `json:"host_contact"`
	Capacity      int        `json:"capacity"`
	Published     bool       `json:"published"`
	PublishAt     *time.Time `json:"publish_at"`
}

func (a *API) listPublicEvents(w http.ResponseWriter, r *http.Request) {
	events, err := a.store.ListPublicEvents(r.Context(), a.now())
	if err != nil {
		storeError(w, err, "events not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": a.eventResponses(events)})
}

func (a *API) getPublicEvent(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	event, err := a.store.GetEvent(r.Context(), id)
	if err != nil {
		storeError(w, err, "event not found")
		return
	}
	if !isPubliclyVisible(event, a.now()) {
		writeError(w, http.StatusNotFound, "not_found", "event not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"event": a.eventResponse(event)})
}

func (a *API) adminListEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	events, err := a.store.ListEvents(r.Context())
	if err != nil {
		storeError(w, err, "events not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": a.eventResponses(events)})
}

func (a *API) adminGetEvent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	event, err := a.store.GetEvent(r.Context(), id)
	if err != nil {
		storeError(w, err, "event not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"event": a.eventResponse(event)})
}

func (a *API) adminCreateEvent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	input, ok := decodeEventRequest(w, r)
	if !ok {
		return
	}
	event, err := a.store.CreateEvent(r.Context(), input)
	if err != nil {
		storeError(w, err, "event not found")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"event": a.eventResponse(event)})
}

func (a *API) adminUpdateEvent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	input, ok := decodeEventRequest(w, r)
	if !ok {
		return
	}
	event, err := a.store.UpdateEvent(r.Context(), id, input)
	if err != nil {
		storeError(w, err, "event not found")
		return
	}
	// Editing an event invalidates every pending reminder: the schedule, the
	// date, and the message copy may all have changed. Rebuild them for the
	// confirmed roster in one transaction. A reconciliation failure leaves
	// the event edited but its reminders stale, so it is reported rather
	// than swallowed.
	if err := a.reconcileEventReminders(r, event); err != nil {
		writeError(w, http.StatusInternalServerError, "reminder_reconciliation_failed", "the event was updated but its reminder emails could not be rescheduled — please save the event again")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"event": a.eventResponse(event)})
}

func (a *API) adminDeleteEvent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := a.store.DeleteEvent(r.Context(), id); err != nil {
		storeError(w, err, "event not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeEventRequest(w http.ResponseWriter, r *http.Request) (store.EventInput, bool) {
	var req eventRequest
	if !decodeJSON(w, r, &req) {
		return store.EventInput{}, false
	}
	if msg := validateEventFields(req); msg != "" {
		writeError(w, http.StatusBadRequest, "invalid_event", msg)
		return store.EventInput{}, false
	}
	html, err := markdown.Render(req.DescriptionMD)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_markdown", "the event description could not be rendered")
		return store.EventInput{}, false
	}

	return store.EventInput{
		Title:           strings.TrimSpace(req.Title),
		BannerImage:     strings.TrimSpace(req.BannerImage),
		EventDate:       strings.TrimSpace(req.EventDate),
		StartTime:       strings.TrimSpace(req.StartTime),
		EndTime:         strings.TrimSpace(req.EndTime),
		DescriptionMD:   req.DescriptionMD,
		DescriptionHTML: html,
		Location:        strings.TrimSpace(req.Location),
		HostName:        strings.TrimSpace(req.HostName),
		HostContact:     strings.TrimSpace(req.HostContact),
		Capacity:        req.Capacity,
		Published:       req.Published,
		PublishAt:       req.PublishAt,
	}, true
}

func validateEventFields(req eventRequest) string {
	if strings.TrimSpace(req.Title) == "" {
		return "event title is required"
	}
	if len(req.Title) > 200 {
		return "event title must be 200 characters or fewer"
	}
	if req.Capacity <= 0 || req.Capacity > 1000 {
		return "event capacity must be between 1 and 1000"
	}
	if _, err := time.Parse("2006-01-02", req.EventDate); err != nil {
		return "event date must use YYYY-MM-DD"
	}
	if req.StartTime != "" && !validClockTime(req.StartTime) {
		return "start time must use HH:MM"
	}
	if req.EndTime != "" && !validClockTime(req.EndTime) {
		return "end time must use HH:MM"
	}
	if len(req.DescriptionMD) > 50000 {
		return "event description is too long"
	}
	if len(req.Location) > 300 || len(req.HostName) > 160 || len(req.HostContact) > 300 {
		return "location and host fields are too long"
	}
	if !validImageReference(req.BannerImage) {
		return "banner image must be an image uploaded to this site (a site-relative path)"
	}
	return ""
}

func validClockTime(value string) bool {
	_, err := time.Parse("15:04", value)
	return err == nil
}

// validImageReference accepts only site-relative paths. External image URLs
// can never render — the Content-Security-Policy restricts images to the
// site's own origin — so accepting them would silently produce broken
// banners. Operators upload images through the upload endpoint and reference
// the returned path.
func validImageReference(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return true
	}
	if len(value) > 1000 {
		return false
	}
	return strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//")
}

func isPubliclyVisible(event store.Event, now time.Time) bool {
	return event.Published && (event.PublishAt == nil || !event.PublishAt.After(now))
}

func (a *API) eventResponses(events []store.Event) []eventResponse {
	out := make([]eventResponse, 0, len(events))
	for _, event := range events {
		out = append(out, a.eventResponse(event))
	}
	return out
}

func (a *API) eventResponse(event store.Event) eventResponse {
	remaining := event.Capacity - event.SignupCount
	if remaining < 0 {
		remaining = 0
	}
	return eventResponse{
		Event:            event,
		PublicationState: publicationState(event, a.now()),
		SpotsRemaining:   remaining,
	}
}

func publicationState(event store.Event, now time.Time) string {
	if !event.Published {
		return "draft"
	}
	if event.PublishAt != nil && event.PublishAt.After(now) {
		return "scheduled"
	}
	return "live"
}

type signupRequest struct {
	PartySize int    `json:"party_size"`
	Notes     string `json:"notes"`
}

func (a *API) createSignup(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	eventID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req signupRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.PartySize < 1 || req.PartySize > 4 {
		writeError(w, http.StatusBadRequest, "invalid_party_size", "party size must be between 1 and 4")
		return
	}
	if len(req.Notes) > 1000 {
		writeError(w, http.StatusBadRequest, "invalid_notes", "notes must be 1000 characters or fewer")
		return
	}

	// Reminder jobs are computed up front and inserted in the same
	// transaction as the signup itself — a signup with silently missing
	// reminders was the original defect, and post-commit insertion could
	// never be made reliable without atomicity.
	reminders := a.signupReminderJobs(r, user, eventID, req.PartySize)
	signup, err := a.store.CreateSignup(r.Context(), store.SignupInput{
		EventID:   eventID,
		UserID:    &user.ID,
		PartySize: req.PartySize,
		Notes:     strings.TrimSpace(req.Notes),
		Reminders: reminders,
	})
	if err != nil {
		storeError(w, err, "event not found")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"signup": signup})
}

func (a *API) cancelSignup(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	signup, err := a.store.GetSignup(r.Context(), id)
	if err != nil {
		storeError(w, err, "signup not found")
		return
	}
	if signup.UserID == nil || (*signup.UserID != user.ID && !store.CanAdminister(user.Role)) {
		writeError(w, http.StatusForbidden, "forbidden", "you can only cancel your own signup")
		return
	}
	cancelled, err := a.store.CancelSignup(r.Context(), id)
	if err != nil {
		storeError(w, err, "signup not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"signup": cancelled})
}

// listMySignups returns the authenticated member's own signups so the public
// interface can show "you are signed up" state and offer cancellation.
func (a *API) listMySignups(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return
	}
	signups, err := a.store.ListSignupsForUser(r.Context(), user.ID)
	if err != nil {
		storeError(w, err, "signups not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"signups": signups})
}

func (a *API) adminListSignups(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	eventID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	roster, err := a.store.ListRosterForEvent(r.Context(), eventID)
	if err != nil {
		storeError(w, err, "signups not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"signups": roster})
}

// signupReminderJobs computes the reminder jobs for one signup. The signup
// id is not known yet — the store fills it in when the jobs are inserted
// atomically with the signup row. Events or dates that cannot produce a
// schedule yield no jobs rather than an error: the signup itself is the
// primary action and reminder computation cannot fail for input reasons the
// member controls.
func (a *API) signupReminderJobs(r *http.Request, user store.User, eventID int64, partySize int) []store.EmailJobInput {
	event, err := a.store.GetEvent(r.Context(), eventID)
	if err != nil {
		return nil
	}
	slots, err := reminder.Schedule(event.EventDate, event.StartTime, a.now())
	if err != nil {
		return nil
	}
	jobs := make([]store.EmailJobInput, 0, len(slots))
	for _, slot := range slots {
		subject, body := reminder.Message(slot.Kind, event.Title, event.EventDate, event.StartTime, partySize)
		jobs = append(jobs, store.EmailJobInput{
			EventID:     &eventID,
			ToAddress:   user.Email,
			Subject:     subject,
			Body:        body,
			ScheduledAt: slot.When,
		})
	}
	return jobs
}

// reconcileEventReminders rebuilds the pending reminders for every confirmed
// signup on an event after the event is edited. Cancelled signups keep no
// reminders; sent reminders are history and are not rewritten.
func (a *API) reconcileEventReminders(r *http.Request, event store.Event) error {
	roster, err := a.store.ListRosterForEvent(r.Context(), event.ID)
	if err != nil {
		return err
	}
	slots, err := reminder.Schedule(event.EventDate, event.StartTime, a.now())
	if err != nil {
		return err
	}
	var jobs []store.EmailJobInput
	for _, entry := range roster {
		if entry.Status != "confirmed" {
			continue
		}
		if entry.MemberEmail == "" {
			continue
		}
		for _, slot := range slots {
			subject, body := reminder.Message(slot.Kind, event.Title, event.EventDate, event.StartTime, entry.PartySize)
			signupID := entry.ID
			jobs = append(jobs, store.EmailJobInput{
				EventID:     &event.ID,
				SignupID:    &signupID,
				ToAddress:   entry.MemberEmail,
				Subject:     subject,
				Body:        body,
				ScheduledAt: slot.When,
			})
		}
	}
	return a.store.ReconcileEventReminders(r.Context(), event.ID, jobs)
}
