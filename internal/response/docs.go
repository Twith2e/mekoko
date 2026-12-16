package response

// These types exist only for the Swagger docs, which swag generates from the
// handler annotations:
//
//	swag init -g cmd/api/main.go -o docs --outputTypes go,json,yaml --exclude internal/providers
//
// swag handles generic
// types poorly, so annotations describe APIResponse[T] with these plain
// types instead. They have the same JSON shape.

// SuccessResponse is the body of a success reply. Annotations fill in data,
// as in response.SuccessResponse{data=auth.LoginResponse}. page, limit and
// total are only set by list endpoints.
type SuccessResponse struct {
	Status  string `json:"status" example:"success"`
	Message string `json:"message,omitempty"`
	Data    any    `json:"data,omitempty"`
	Page    int    `json:"page,omitempty"`
	Limit   int    `json:"limit,omitempty"`
	Total   int64  `json:"total,omitempty"`
}

// ErrorResponse is the body of every error reply.
type ErrorResponse struct {
	Status string   `json:"status" example:"error"`
	Error  APIError `json:"error"`
}

// MessageResponse is the body of a success reply that carries no data.
type MessageResponse struct {
	Status  string `json:"status" example:"success"`
	Message string `json:"message"`
}
