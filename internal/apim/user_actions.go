package apim

import "strings"

// EventTypeUserAction is the event_type Moesif records for product events.
// In real API Platform data every event carries it, including ones the
// console fires by itself, so the type alone cannot tell them apart.
const EventTypeUserAction = "user_action"

// isAutomaticEvent reports whether an event fires on its own rather than
// from a user's action (checked against orgimalna's real events,
// 2026-11-02): page views (Component-Viewed-Page, Landing-SignIn-Viewed,
// Portal-Viewed-Home, QuickStart-Viewed) fire when a page opens, and
// Gateway-Activated fires when the deploy page loads.
func isAutomaticEvent(actionName string) bool {
	return strings.Contains(actionName, "Viewed") || actionName == ActionNameGatewayActivated
}

// CountUserActions counts the events a user triggered, leaving out
// automatic console events. It is returned as eventsFound (mentor decision,
// 2026-11-02).
func CountUserActions(hits []RawHit) int {
	n := 0
	for _, hit := range hits {
		if hit.Source.EventType == EventTypeUserAction && !isAutomaticEvent(hit.Source.ActionName) {
			n++
		}
	}
	return n
}
