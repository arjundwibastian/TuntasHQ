package dto

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
type ReporterRequest struct {
	Department *string `json:"department_name"`
	Phone      *string `json:"phone"`
	Username   *string `json:"username"`
	Password   *string `json:"password"`
	Active     *bool   `json:"active"`
}
type ActionRequest struct {
	Details string `json:"details"`
}
type TicketRequest struct {
	Problem  *string `json:"problem"`
	Location *string `json:"location"`
}
