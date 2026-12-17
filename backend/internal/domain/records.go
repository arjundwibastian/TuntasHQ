package domain

import "time"

type Role string

const (
	AdminRole    Role = "admin"
	ReporterRole Role = "reporter"
)

type Actor struct {
	ID, Username, Department string
	Role                     Role
}
type Reporter struct {
	ID, Department, Phone, Binding string
	Active                         bool
	Username                       *string
	CreatedAt, UpdatedAt           time.Time
}
type Status string

const (
	Open       Status = "open"
	InProgress Status = "in_progress"
	Resolved   Status = "resolved"
)

type TicketSource string

const (
	WhatsAppSource TicketSource = "whatsapp"
	WebSource      TicketSource = "web"
)

type Ticket struct {
	ID, Reference, Department, Problem, Location string
	ReporterID                                   *string
	Status                                       Status
	Source                                       TicketSource
	CreatedAt, UpdatedAt                         time.Time
	ResolvedAt                                   *time.Time
}
type Action struct {
	ID, TicketID, Kind, Details, CreatedBy string
	CreatedAt                              time.Time
	UpdatedBy                              *string
	UpdatedAt                              *time.Time
}
type State string

const (
	Problem   State = "waiting_problem"
	Location  State = "waiting_location"
	Submitted State = "submitted"
	Cancelled State = "cancelled"
	Expired   State = "expired"
	Failed    State = "failed"
)

func (s State) Active() bool { return s == Problem || s == Location }

type Draft struct {
	ID, Problem, Location, Reason string
	State                         State
	LastMessage, ExpiresAt        time.Time
	Revision                      int
}
type Message struct {
	ID, Phone, Kind, Text string
	SentAt, ReceivedAt    time.Time
}
type Receipt struct {
	ID, Status string
	At         time.Time
}
type Notice struct {
	Key, Purpose, Body, SessionID, TicketID, Group string
	State                                          State
	Part                                           int
}
type Dispatch struct {
	ID, Claim, Phone, Body, ReporterID, Binding, SessionID, Purpose string
	State                                                           State
	Attempts                                                        int
}
