package riskevaluate

// Decision constants.
const (
	DecisionApprove = "APPROVE"
	DecisionReject  = "REJECT"
	DecisionReduce  = "REDUCE"
)

// Rejection reason constants.
const (
	ReasonDailyLossLimitExceeded    = "DAILY_LOSS_LIMIT_EXCEEDED"
	ReasonPortfolioExposureExceeded = "PORTFOLIO_EXPOSURE_EXCEEDED"
	ReasonSymbolExposureExceeded    = "SYMBOL_EXPOSURE_EXCEEDED"
	ReasonMaxOpenPositionsReached   = "MAX_OPEN_POSITIONS_REACHED"
	ReasonConsecutiveLossesExceeded = "CONSECUTIVE_LOSSES_EXCEEDED"
	ReasonInsufficientBalance       = "INSUFFICIENT_BALANCE"

	// SELL closes open longs; these are the only reasons a SELL is rejected.
	ReasonNoPositionToSell   = "NO_POSITION_TO_SELL"
	ReasonSellAlreadyPending = "SELL_ALREADY_PENDING"
)
