package moesif

// EventTypeUserAction is the event_type Moesif records for actions a user
// triggered in the product (a click, a step, a skip). Other event types,
// such as the console's own automatic requests, are not user actions.
const EventTypeUserAction = "user_action"

// CountUserActions counts the events a user triggered, leaving out
// automatic console requests. It is returned as eventsFound (mentor
// decision, 2026-11-02).
func CountUserActions(hits []RawHit) int {
	n := 0
	for _, hit := range hits {
		if hit.Source.EventType == EventTypeUserAction {
			n++
		}
	}
	return n
}
