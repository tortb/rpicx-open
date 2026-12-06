package mail

import "fmt"

func formatMoney(amount float64, currency string) string {
	switch currency {
	case "CNY":
		return fmt.Sprintf("¥%.2f", amount)
	case "USD":
		return fmt.Sprintf("$%.2f", amount)
	default:
		return fmt.Sprintf("%.2f %s", amount, currency)
	}
}

func formatDays(n int) string {
	if n <= 0 {
		return "0"
	}
	return fmt.Sprint(n)
}
