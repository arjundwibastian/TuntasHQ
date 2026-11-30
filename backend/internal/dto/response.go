package dto

type Data[T any] struct {
	Data T `json:"data"`
}
type Meta struct {
	Page    int  `json:"page"`
	Limit   int  `json:"limit"`
	HasMore bool `json:"has_more"`
}
type List[T any] struct {
	Data []T  `json:"data"`
	Meta Meta `json:"meta"`
}
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type Failure struct {
	Error Error `json:"error"`
}
