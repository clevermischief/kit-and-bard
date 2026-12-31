package notify

// ReviewReady queues the notice that last week's or last month's review can be looked at.
// It names no card and no figure: alerts never carry listening history.
func (s *Service) ReviewReady(kind string) {
	title, body := s.text.Text("notify_review_week_title"), s.text.Text("notify_review_week_body")
	if kind == "month" {
		title, body = s.text.Text("notify_review_month_title"), s.text.Text("notify_review_month_body")
	}
	s.Notify(Message{Event: EventReview, Key: EventReview + "\x00" + kind, Priority: 2, Title: title, Body: body})
}
