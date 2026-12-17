package dto

type Account struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	Department string `json:"department_name"`
}
type AdminLogin struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
}
type Reporter struct {
	ID         string  `json:"id"`
	Department string  `json:"department_name"`
	Phone      string  `json:"phone"`
	Username   *string `json:"username"`
	Active     bool    `json:"active"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
}
type Ticket struct {
	ID         string  `json:"id"`
	Reference  string  `json:"reference"`
	Department string  `json:"department_name"`
	Problem    string  `json:"problem"`
	Location   string  `json:"location"`
	Status     string  `json:"status"`
	Source     string  `json:"source"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
	ResolvedAt *string `json:"resolved_at"`
}
type AdminTicket struct {
	Ticket
	ReporterID *string `json:"reporter_id"`
}
type TicketDetail struct {
	AdminTicket
	Actions []Action `json:"actions"`
}
type Action struct {
	ID        string  `json:"id"`
	TicketID  string  `json:"ticket_id"`
	Kind      string  `json:"kind"`
	Details   string  `json:"details"`
	CreatedBy string  `json:"created_by"`
	CreatedAt string  `json:"created_at"`
	UpdatedBy *string `json:"updated_by"`
	UpdatedAt *string `json:"updated_at"`
}
type PortalMeta struct {
	Meta
	Total       int64    `json:"total"`
	Departments []string `json:"departments"`
}
type PortalList struct {
	Data []Ticket   `json:"data"`
	Meta PortalMeta `json:"meta"`
}
