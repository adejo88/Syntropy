package agents

import "math"

// DebitTotal is the wallet debit for a voucher batch.
// unitPrice 0 means "use package price". Any other unitPrice must equal pkgPrice.
// Overflow is rejected so a huge qty cannot wrap int64 and credit the wallet.
func DebitTotal(pkgPrice, unitPrice int64, qty int) (int64, error) {
	if qty < 1 || qty > 500 {
		return 0, ErrInvalidInput
	}
	price := pkgPrice
	if unitPrice != 0 {
		if unitPrice != pkgPrice {
			return 0, ErrInvalidInput
		}
		price = unitPrice
	}
	if price <= 0 {
		return 0, ErrInvalidInput
	}
	if int64(qty) > math.MaxInt64/price {
		return 0, ErrInvalidInput
	}
	return price * int64(qty), nil
}
