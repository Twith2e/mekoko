package response

import (
	"errors"
	appErr "mekoko/internal/errors"
	"net/http"
)

type ErrorMapping struct {
	Status int
	Error  APIError
}

func MapError(err error) ErrorMapping {
	switch err {
	case appErr.ErrInvalidRequestBody:
		return ErrorMapping{
			Status: http.StatusBadRequest,
			Error: APIError{
				Code:    "INVALID_REQUEST_BODY",
				Message: appErr.ErrInvalidRequestBody.Error(),
			},
		}

	case appErr.ErrInvalidPasswordLength:
		return ErrorMapping{
			Status: http.StatusUnprocessableEntity,
			Error: APIError{
				Code:    "INVALID_PASSWORD_LENGTH",
				Message: appErr.ErrInvalidPasswordLength.Error(),
			},
		}

	case appErr.ErrInvalidPassword:
		return ErrorMapping{
			Status: http.StatusUnprocessableEntity,
			Error: APIError{
				Code:    "INVALID_PASSWORD",
				Message: appErr.ErrInvalidPassword.Error(),
			},
		}

	case appErr.ErrRegisteringUser:
		return ErrorMapping{
			Status: http.StatusInternalServerError,
			Error: APIError{
				Code:    "FAILED_TO_REGISTER_USER",
				Message: appErr.ErrRegisteringUser.Error(),
			},
		}

	case appErr.ErrPasswordMismatch:
		return ErrorMapping{
			Status: http.StatusUnprocessableEntity,
			Error: APIError{
				Code:    "PASSWORDS_DO_NOT_MATCH",
				Message: appErr.ErrPasswordMismatch.Error(),
			},
		}

	case appErr.ErrFindingUser:
		return ErrorMapping{
			Status: http.StatusNotFound,
			Error: APIError{
				Code:    "USER_NOT_FOUND",
				Message: appErr.ErrFindingUser.Error(),
			},
		}

	case appErr.ErrInvalidCredentials:
		return ErrorMapping{
			Status: http.StatusUnauthorized,
			Error: APIError{
				Code:    "INVALID_CREDENTIALS",
				Message: appErr.ErrInvalidCredentials.Error(),
			},
		}

	case appErr.ErrUserExists:
		return ErrorMapping{
			Status: http.StatusConflict,
			Error: APIError{
				Code:    "USER_ALREADY_EXISTS",
				Message: "User already exists. Please log in instead.",
			},
		}

	case appErr.ErrUnauthorized:
		return ErrorMapping{
			Status: http.StatusUnauthorized,
			Error: APIError{
				Code:    "UNAUTHORIZED",
				Message: appErr.ErrUnauthorized.Error(),
			},
		}

	case appErr.ErrForbidden:
		return ErrorMapping{
			Status: http.StatusForbidden,
			Error: APIError{
				Code:    "FORBIDDEN",
				Message: "You do not have permission to access this resource.",
			},
		}

	case appErr.ErrInvalidSession:
		return ErrorMapping{
			Status: http.StatusUnauthorized,
			Error: APIError{
				Code:    "INVALID_SESSION",
				Message: appErr.ErrInvalidSession.Error(),
			},
		}

	case appErr.ErrRefreshingAccessToken:
		return ErrorMapping{
			Status: http.StatusInternalServerError,
			Error: APIError{
				Code:    "REFRESH_TOKEN_ERROR",
				Message: appErr.ErrRefreshingAccessToken.Error(),
			},
		}

	case appErr.ErrTooManyRequests:
		return ErrorMapping{
			Status: http.StatusTooManyRequests,
			Error: APIError{
				Code:    "TOO_MANY_REQUESTS",
				Message: appErr.ErrTooManyRequests.Error(),
			},
		}

	case appErr.ErrPasswordResetUserNotFound:
		return ErrorMapping{
			Status: http.StatusNotFound,
			Error: APIError{
				Code:    "EMAIL_DOES_NOT_EXIST",
				Message: appErr.ErrPasswordResetUserNotFound.Error(),
			},
		}

	case appErr.ErrInvalidToken:
		return ErrorMapping{
			Status: http.StatusUnauthorized,
			Error: APIError{
				Code:    "INVALID_TOKEN",
				Message: appErr.ErrInvalidToken.Error(),
			},
		}

	case appErr.ErrInvalidRequestQuery:
		return ErrorMapping{
			Status: http.StatusBadRequest,
			Error: APIError{
				Code:    "INVALID_REQUEST_QUERY",
				Message: appErr.ErrInvalidRequestQuery.Error(),
			},
		}

	case appErr.ErrInvalidPriceRange:
		return ErrorMapping{
			Status: http.StatusBadRequest,
			Error: APIError{
				Code:    "INVALID_PRICE_RANGE",
				Message: appErr.ErrInvalidPriceRange.Error(),
			},
		}

	case appErr.ErrInvalidAmount:
		return ErrorMapping{
			Status: http.StatusBadRequest,
			Error: APIError{
				Code:    "INVALID_AMOUNT",
				Message: appErr.ErrInvalidAmount.Error(),
			},
		}

	case appErr.ErrProfileNotFound:
		return ErrorMapping{
			Status: http.StatusNotFound,
			Error: APIError{
				Code:    "PROFILE_NOT_FOUND",
				Message: appErr.ErrProfileNotFound.Error(),
			},
		}

	case appErr.ErrFindingUser:
		return ErrorMapping{
			Status: http.StatusInternalServerError,
			Error: APIError{
				Code:    "FINDING_USER_ERROR",
				Message: appErr.ErrFindingUser.Error(),
			},
		}

	case appErr.ErrStockInsufficient:
		return ErrorMapping{
			Status: http.StatusBadRequest,
			Error: APIError{
				Code:    "STOCK_INSUFFICIENT",
				Message: appErr.ErrStockInsufficient.Error(),
			},
		}

	case appErr.ErrCreatingOrder:
		return ErrorMapping{
			Status: http.StatusInternalServerError,
			Error: APIError{
				Code:    "CREATING_ORDER_ERROR",
				Message: appErr.ErrCreatingOrder.Error(),
			},
		}

	case appErr.ErrServiceUnavailable:
		return ErrorMapping{
			Status: http.StatusServiceUnavailable,
			Error: APIError{
				Code:    "SERVICE_UNAVAILABLE",
				Message: appErr.ErrServiceUnavailable.Error(),
			},
		}

	case appErr.ErrOrderAlreadyPaid:
		return ErrorMapping{
			Status: http.StatusConflict,
			Error: APIError{
				Code:    "ORDER_ALREADY_PAID",
				Message: appErr.ErrOrderAlreadyPaid.Error(),
			},
		}

	case appErr.ErrPaymentNotFound:
		return ErrorMapping{
			Status: http.StatusNotFound,
			Error: APIError{
				Code:    "PAYMENT_NOT_FOUND",
				Message: appErr.ErrPaymentNotFound.Error(),
			},
		}

	case appErr.ErrCreatingPayment:
		return ErrorMapping{
			Status: http.StatusInternalServerError,
			Error: APIError{
				Code:    "CREATING_PAYMENT_ERROR",
				Message: appErr.ErrCreatingPayment.Error(),
			},
		}

	case appErr.ErrVerifyingTransaction:
		return ErrorMapping{
			Status: http.StatusInternalServerError,
			Error: APIError{
				Code:    "VERIFYING_TRANSACTION_ERROR",
				Message: appErr.ErrVerifyingTransaction.Error(),
			},
		}

	case appErr.ErrOrderNotFound:
		return ErrorMapping{
			Status: http.StatusNotFound,
			Error: APIError{
				Code:    "ORDER_NOT_FOUND",
				Message: appErr.ErrOrderNotFound.Error(),
			},
		}

	case appErr.ErrFindingPayment:
		return ErrorMapping{
			Status: http.StatusInternalServerError,
			Error: APIError{
				Code:    "FINDING_PAYMENT_ERROR",
				Message: appErr.ErrFindingPayment.Error(),
			},
		}

	default:
		var paystackError *appErr.PaystackError
		if errors.As(err, &paystackError) {
			return ErrorMapping{
				Status: paystackError.Status,
				Error:  APIError{Code: "PAYSTACK_ERROR", Message: paystackError.Message},
			}
		}
		return ErrorMapping{
			Status: http.StatusInternalServerError,
			Error: APIError{
				Code:    "INTERNAL_SERVER_ERROR",
				Message: "An error occured, please try again",
			},
		}
	}
}
