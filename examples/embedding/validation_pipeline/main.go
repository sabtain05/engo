package main

import (
	"fmt"
	"log"

	"github.com/sabtain05/engo/pkg/engo"
)

type Invoice struct {
	Customer string  `json:"customer"`
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
	Items    int     `json:"items"`
}

type ValidationReport struct {
	Valid  bool     `json:"valid"`
	Errors []string `json:"errors"`
}

const validationRule = `
use "text".

create variable named errors set to [].
create variable named allowed_currencies set to ["USD", "EUR", "PKR"].

create variable named trimmed_customer set to call text.trim with invoice["customer"].
create variable named customer_len set to call length with trimmed_customer.
check if customer_len equals 0.
    call push with errors and "customer name is required".
end check.

create variable named has_currency set to call contains with allowed_currencies and invoice["currency"].
check if not has_currency.
    call push with errors and "unsupported currency: " plus invoice["currency"].
end check.

check if invoice["amount"] is at most 0.
    call push with errors and "amount must be positive".
end check.

check if invoice["items"] is less than 1.
    call push with errors and "invoice must include at least one item".
end check.

create variable named error_count set to call length with errors.
create variable named report set to {"valid": error_count equals 0, "errors": errors}.
`

func main() {
	baseOpts := engo.DefaultSandboxOptions().WithGlobal("invoice", Invoice{})
	prog, err := engo.Compile(validationRule, baseOpts)
	if err != nil {
		log.Fatalf("compile failed: %v", err)
	}

	invoices := []Invoice{
		{Customer: "Acme Corp", Currency: "USD", Amount: 450.50, Items: 3},
		{Customer: "   ", Currency: "XYZ", Amount: -10, Items: 0},
	}

	for _, inv := range invoices {
		res, err := prog.Run(baseOpts.WithGlobal("invoice", inv))
		if err != nil {
			log.Fatalf("run failed: %v", err)
		}
		var report ValidationReport
		if err := res.Decode("report", &report); err != nil {
			log.Fatalf("decode failed: %v", err)
		}
		fmt.Printf("customer=%q -> valid=%v errors=%v\n", inv.Customer, report.Valid, report.Errors)
	}
}
